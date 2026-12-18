package user

import (
	"context"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"

	"gorm.io/gorm"
)

// 统计全量重构用到的业务库聚合查询
// 与按日定时统计的单日窗口查询不同，这里一次取回整段区间并按「归属键 + 统计日」分组，
// 避免逐日重跑时对无 join_time / created_at 索引的用户表与订单表反复全表扫描

// DayAggregate 按「业务员编码 + 统计日」聚合的一行，Count 与 Amount 按查询语义只填其一
type DayAggregate struct {
	Key    string    // 业务员编码（已归一化去空白，空编码的散客不返回）
	Day    time.Time // 统计日（已归一到当日零点）
	Count  int64     // 计数类查询的结果
	Amount float64   // 充值类查询的结果
}

// AgentDayAggregate 按「代理 ID + 统计日」聚合的一行，口径同 DayAggregate
// 代理维度直接用整型 ID（aa_user.agent_id 指向主库 promotion_agent.id），免去字符串键转换
type AgentDayAggregate struct {
	AgentID int64
	Day     time.Time
	Count   int64
	Amount  float64
}

// RechargeOrder 代理累计重放所需的一条成功订单：归属代理、金额与用于排序的时间
type RechargeOrder struct {
	ID        uint
	AgentID   int64
	Amount    float64
	CreatedAt time.Time
}

// channelDayRow 归属键维度的分组扫描行
// 列名避开 MySQL 保留字（count / key），业务员与代理两维度共用，未选择的那一列保持零值
type channelDayRow struct {
	ChannelCode string    `gorm:"column:channel_code"`
	AgentID     int64     `gorm:"column:agent_id"`
	StatDay     time.Time `gorm:"column:stat_day"`
	Cnt         int64     `gorm:"column:cnt"`
	Amount      float64   `gorm:"column:amount"`
}

// minTimeRow 取最早时间的扫描行
type minTimeRow struct {
	MinTime time.Time `gorm:"column:min_time"`
}

// groupKey 归属列的选择与分组片段
type groupKey struct {
	sel string // 选择片段：分组表达式 AS 扫描行的同名列
	grp string // 分组片段：与选择片段同源的表达式
}

// newGroupKey 以 COALESCE 把 NULL 归到零值后构造归属列片段
// 列名取标识符末段（别名去表名限定），分组不能可靠地引用选择别名，故选择与分组两段分开保存
func newGroupKey(column, zero string) groupKey {
	expr := "COALESCE(" + column + ", " + zero + ")"
	alias := column[strings.LastIndex(column, ".")+1:]
	return groupKey{sel: expr + " AS " + alias, grp: expr}
}

// AggregateUsersByChannelDays 按「业务员编码 + 注册日」统计 [from, to) 内的新增用户数
// 口径与 CountUsersByChannel 一致：注册日取自 join_time，编码为空的散客被剔除
func (r *UserRepository) AggregateUsersByChannelDays(ctx context.Context, from, to time.Time) ([]DayAggregate, error) {
	rows, err := r.aggregateUsers(ctx, from, to, newGroupKey("channel_code", "''"))
	if err != nil {
		return nil, err
	}
	result := make([]DayAggregate, 0, len(rows))
	for _, row := range rows {
		code := normalizeChannelCode(row.ChannelCode)
		if code == "" {
			continue
		}
		result = append(result, DayAggregate{Key: code, Day: dayOnly(row.StatDay), Count: row.Cnt})
	}
	return result, nil
}

// AggregateUsersByAgentDays 按「代理 ID + 注册日」统计 [from, to) 内的新增用户数
// 未绑定代理（agent_id 为 0 或 NULL）的用户被剔除
func (r *UserRepository) AggregateUsersByAgentDays(ctx context.Context, from, to time.Time) ([]AgentDayAggregate, error) {
	rows, err := r.aggregateUsers(ctx, from, to, newGroupKey("agent_id", "0"))
	if err != nil {
		return nil, err
	}
	result := make([]AgentDayAggregate, 0, len(rows))
	for _, row := range rows {
		if row.AgentID == 0 {
			continue
		}
		result = append(result, AgentDayAggregate{AgentID: row.AgentID, Day: dayOnly(row.StatDay), Count: row.Cnt})
	}
	return result, nil
}

// CountUsersByAgent 按代理 ID 统计用户数，返回「代理 ID → 人数」
// period 为 nil 时统计全量在册用户（与 CountUsersByChannel 同口径），否则只统计该窗口内注册的用户
func (r *UserRepository) CountUsersByAgent(ctx context.Context, period *Period) (map[int64]int64, error) {
	key := newGroupKey("agent_id", "0")
	tx := r.DB().WithContext(ctx).
		Table(r.Quote(biz.User{}.TableName())).
		Select(key.sel + ", COUNT(*) AS cnt").
		Where("COALESCE(agent_id, 0) > 0")
	if period != nil {
		tx = tx.Where("join_time >= ? AND join_time < ?", period.From, period.To)
	}

	var rows []channelDayRow
	if err := tx.Group(key.grp).Scan(&rows).Error; err != nil {
		return nil, err
	}

	result := make(map[int64]int64, len(rows))
	for _, row := range rows {
		result[row.AgentID] += row.Cnt
	}
	return result, nil
}

// CountUsersOfAgent 统计绑定单个代理的用户数，period 为 nil 时不限注册窗口
// 口径与 CountUsersByAgent 取该代理的那一项完全一致（同一归属键、同一窗口，无额外过滤），
// 供新增代理时即时建行使用，避免为取一个代理跑全站分组
func (r *UserRepository) CountUsersOfAgent(ctx context.Context, agentID int64, period *Period) (int64, error) {
	if agentID <= 0 {
		return 0, nil
	}
	q := gorm.G[biz.User](r.DB().WithContext(ctx)).Where("COALESCE(agent_id, 0) = ?", agentID)
	if period != nil {
		q = q.Where("join_time >= ? AND join_time < ?", period.From, period.To)
	}
	return q.Count(ctx, "id")
}

// MinUserJoinTime 业务库最早的用户注册时间，无数据时返回零值时间
func (r *UserRepository) MinUserJoinTime(ctx context.Context) (time.Time, error) {
	var row minTimeRow
	err := r.DB().WithContext(ctx).
		Table(r.Quote(biz.User{}.TableName())).
		Select("MIN(join_time) AS min_time").
		Scan(&row).Error
	return row.MinTime, err
}

// aggregateUsers 用户表按归属键与注册日分组的计数查询
func (r *UserRepository) aggregateUsers(ctx context.Context, from, to time.Time, key groupKey) ([]channelDayRow, error) {
	day := "DATE(join_time)"
	var rows []channelDayRow
	err := r.DB().WithContext(ctx).
		Table(r.Quote(biz.User{}.TableName())).
		Select(key.sel+", "+day+" AS stat_day, COUNT(*) AS cnt").
		Where("join_time >= ? AND join_time < ?", from, to).
		Group(key.grp + ", " + day).
		Scan(&rows).Error
	return rows, err
}

// AggregateRechargeByChannelDays 按「业务员编码 + 订单日」统计 [from, to) 内的充值金额
// 口径与 SumRechargeByChannel 一致：仅支付成功订单、按订单创建时间归日、归属取下单用户的业务员编码
func (r *RechargeRepository) AggregateRechargeByChannelDays(ctx context.Context, from, to time.Time) ([]DayAggregate, error) {
	rows, err := r.aggregateRecharge(ctx, from, to, newGroupKey(orderUserAlias+".channel_code", "''"))
	if err != nil {
		return nil, err
	}
	result := make([]DayAggregate, 0, len(rows))
	for _, row := range rows {
		code := normalizeChannelCode(row.ChannelCode)
		if code == "" {
			continue
		}
		result = append(result, DayAggregate{Key: code, Day: dayOnly(row.StatDay), Amount: row.Amount})
	}
	return result, nil
}

// AggregateRechargeByAgentDays 按「代理 ID + 订单日」统计 [from, to) 内的充值金额
// 归属取下单用户的 aa_user.agent_id，未绑定代理的订单被剔除
func (r *RechargeRepository) AggregateRechargeByAgentDays(ctx context.Context, from, to time.Time) ([]AgentDayAggregate, error) {
	rows, err := r.aggregateRecharge(ctx, from, to, newGroupKey(orderUserAlias+".agent_id", "0"))
	if err != nil {
		return nil, err
	}
	result := make([]AgentDayAggregate, 0, len(rows))
	for _, row := range rows {
		if row.AgentID == 0 {
			continue
		}
		result = append(result, AgentDayAggregate{AgentID: row.AgentID, Day: dayOnly(row.StatDay), Amount: row.Amount})
	}
	return result, nil
}

// SumRechargeByAgent 按代理 ID 统计时间窗口内的充值金额合计，返回「代理 ID → 金额」
// 口径与 SumRechargeByChannel 一致：仅支付成功订单、按订单创建时间归入窗口；归属取下单用户的 aa_user.agent_id
func (r *RechargeRepository) SumRechargeByAgent(ctx context.Context, period Period) (map[int64]float64, error) {
	key := newGroupKey(orderUserAlias+".agent_id", "0")
	var rows []channelDayRow
	err := r.DB().WithContext(ctx).
		Table(r.Quote(biz.PayxOrder{}.TableName())+" AS "+orderAlias).
		Joins(r.userJoin()).
		Where(orderAlias+".status = ?", biz.PayOrderStatusSuccess).
		Where(orderAlias+".created_at >= ? AND "+orderAlias+".created_at < ?", period.From, period.To).
		Where(orderUserAlias + ".agent_id > 0").
		Select(key.sel + ", COALESCE(SUM(" + orderAlias + ".amount), 0) AS amount").
		Group(key.grp).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	result := make(map[int64]float64, len(rows))
	for _, row := range rows {
		result[row.AgentID] += row.Amount
	}
	return result, nil
}

// SumRechargeOfAgent 统计单个代理团队在窗口内的充值金额合计
// 口径与 SumRechargeByAgent 取该代理的那一项完全一致，仅把归属键收窄到单个代理
func (r *RechargeRepository) SumRechargeOfAgent(ctx context.Context, agentID int64, period Period) (float64, error) {
	if agentID <= 0 {
		return 0, nil
	}
	var row channelDayRow
	err := r.DB().WithContext(ctx).
		Table(r.Quote(biz.PayxOrder{}.TableName())+" AS "+orderAlias).
		Joins(r.userJoin()).
		Where(orderAlias+".status = ?", biz.PayOrderStatusSuccess).
		Where(orderAlias+".created_at >= ? AND "+orderAlias+".created_at < ?", period.From, period.To).
		Where(orderUserAlias+".agent_id = ?", agentID).
		Select("COALESCE(SUM(" + orderAlias + ".amount), 0) AS amount").
		Scan(&row).Error
	if err != nil {
		return 0, err
	}
	return row.Amount, nil
}

// MinOrderCreatedAt 业务库最早的成功订单创建时间，无数据时返回零值时间
// 与对账口径一致只看支付成功订单，避免把未支付订单的日期算进重构区间
func (r *RechargeRepository) MinOrderCreatedAt(ctx context.Context) (time.Time, error) {
	var row minTimeRow
	err := r.DB().WithContext(ctx).
		Table(r.Quote(biz.PayxOrder{}.TableName())+" AS "+orderAlias).
		Select(orderAlias+".created_at AS min_time").
		Where(orderAlias+".status = ?", biz.PayOrderStatusSuccess).
		Order(orderAlias + ".created_at ASC").
		Limit(1).
		Scan(&row).Error
	return row.MinTime, err
}

// ScanSuccessOrdersAfter 按「创建时间 + 主键」升序游标读取成功订单，供代理累计逐笔重放
// after 为 nil 时从头开始；仅取支付成功且下单用户绑定代理（agent_id > 0）的订单，
// 必须逐笔重放才能还原「本笔收益按充值前等级比例」的结算口径，按日汇总会把跨等级的同日多笔算错
func (r *RechargeRepository) ScanSuccessOrdersAfter(ctx context.Context, after *RechargeOrder, limit int) ([]RechargeOrder, error) {
	tx := r.DB().WithContext(ctx).
		Table(r.Quote(biz.PayxOrder{}.TableName())+" AS "+orderAlias).
		Joins(r.userJoin()).
		Where(orderAlias+".status = ?", biz.PayOrderStatusSuccess).
		Where(orderUserAlias + ".agent_id > 0")
	if after != nil {
		tx = tx.Where(
			orderAlias+".created_at > ? OR ("+orderAlias+".created_at = ? AND "+orderAlias+".id > ?)",
			after.CreatedAt, after.CreatedAt, after.ID,
		)
	}

	var rows []RechargeOrder
	err := tx.
		Select(orderAlias + ".id, " + orderUserAlias + ".agent_id, " +
			"COALESCE(" + orderAlias + ".amount, 0) AS amount, " + orderAlias + ".created_at").
		Order(orderAlias + ".created_at ASC, " + orderAlias + ".id ASC").
		Limit(limit).
		Scan(&rows).Error
	return rows, err
}

// aggregateRecharge 订单联查用户后按归属键与订单日分组的金额查询
func (r *RechargeRepository) aggregateRecharge(ctx context.Context, from, to time.Time, key groupKey) ([]channelDayRow, error) {
	day := "DATE(" + orderAlias + ".created_at)"
	var rows []channelDayRow
	err := r.DB().WithContext(ctx).
		Table(r.Quote(biz.PayxOrder{}.TableName())+" AS "+orderAlias).
		Joins(r.userJoin()).
		Where(orderAlias+".status = ?", biz.PayOrderStatusSuccess).
		Where(orderAlias+".created_at >= ? AND "+orderAlias+".created_at < ?", from, to).
		Select(key.sel + ", " + day + " AS stat_day, COALESCE(SUM(" + orderAlias + ".amount), 0) AS amount").
		Group(key.grp + ", " + day).
		Scan(&rows).Error
	return rows, err
}

// dayOnly 归一化到当日零点，使数据库回传的日期与 Go 侧窗口计算同源
func dayOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
