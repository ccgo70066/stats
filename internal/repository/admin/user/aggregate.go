package user

import (
	"context"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
)

// Period 左闭右开的统计时间窗口，供按业务员聚合的统计口径使用
type Period struct {
	From time.Time
	To   time.Time
}

// CountUsersByChannel 按业务员编码统计用户数，返回「业务员编码 → 人数」
// period 为 nil 时统计全量在册用户，否则只统计该窗口内注册（join_time）的用户
func (r *UserRepository) CountUsersByChannel(ctx context.Context, period *Period) (map[string]int64, error) {
	// count 是 MySQL 保留字，聚合列统一别名为 cnt
	tx := r.DB().WithContext(ctx).
		Table(r.Quote(biz.User{}.TableName())).
		Select("COALESCE(channel_code, '') AS channel_code, COUNT(*) AS cnt")
	if period != nil {
		tx = tx.Where("join_time >= ? AND join_time < ?", period.From, period.To)
	}

	var rows []channelCountRow
	if err := tx.Group("channel_code").Scan(&rows).Error; err != nil {
		return nil, err
	}

	result := make(map[string]int64, len(rows))
	for _, row := range rows {
		code := normalizeChannelCode(row.ChannelCode)
		if code == "" {
			continue
		}
		result[code] += row.Cnt
	}
	return result, nil
}

// CountNormalUsersByCodes 按业务员编码统计正常状态（status=1）的用户数，返回「业务员编码 → 人数」
// 仅统计入参编码命中的业务员，未出现在结果中的编码表示其名下无正常状态用户，供业务员删除前的占用校验使用
func (r *UserRepository) CountNormalUsersByCodes(ctx context.Context, codes []string) (map[string]int64, error) {
	if len(codes) == 0 {
		return map[string]int64{}, nil
	}

	var rows []channelCountRow
	err := r.DB().WithContext(ctx).
		Table(r.Quote(biz.User{}.TableName())).
		Select("COALESCE(channel_code, '') AS channel_code, COUNT(*) AS cnt").
		Where("status = ?", biz.UserStatusNormal).
		Where("channel_code IN ?", codes).
		Group("channel_code").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	result := make(map[string]int64, len(rows))
	for _, row := range rows {
		code := normalizeChannelCode(row.ChannelCode)
		if code == "" {
			continue
		}
		result[code] += row.Cnt
	}
	return result, nil
}

// channelCountRow 业务员编码维度的计数行
type channelCountRow struct {
	ChannelCode string
	Cnt         int64
}

// CountOnlineUsersByChannel 按业务员编码统计当前在线人数（is_online=1），返回「业务员编码 → 在线人数」
// 在线标记由业务系统的登录与心跳维护，此处直接取快照值，不做超时推算；
// 无业务员编码的散客被剔除，未出现在结果中的业务员表示当前无人在线
func (r *UserRepository) CountOnlineUsersByChannel(ctx context.Context) (map[string]int64, error) {
	var rows []channelCountRow
	err := r.DB().WithContext(ctx).
		Table(r.Quote(biz.User{}.TableName())).
		Select("COALESCE(channel_code, '') AS channel_code, COUNT(*) AS cnt").
		Where("is_online = ?", biz.UserOnline).
		Group("channel_code").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	result := make(map[string]int64, len(rows))
	for _, row := range rows {
		code := normalizeChannelCode(row.ChannelCode)
		if code == "" {
			continue
		}
		result[code] += row.Cnt
	}
	return result, nil
}

// SumRechargeByChannel 按业务员编码统计充值金额合计，返回「业务员编码 → 金额」
// 口径与充值记录列表一致：仅支付成功（status=1）的订单、按订单创建时间归入窗口；
// 订单不直接携带业务员，归属取下单用户在用户表上的业务员编码；
// period 为 nil 时不限时间窗口，统计全部历史成功订单（供重构业务员累计充值使用）
func (r *RechargeRepository) SumRechargeByChannel(ctx context.Context, period *Period) (map[string]float64, error) {
	var rows []channelAmountRow
	tx := r.DB().WithContext(ctx).
		Table(r.Quote(biz.PayxOrder{}.TableName())+" AS "+orderAlias).
		Joins(r.userJoin()).
		Where(orderAlias+".status = ?", biz.PayOrderStatusSuccess)
	if period != nil {
		tx = tx.Where(orderAlias+".created_at >= ? AND "+orderAlias+".created_at < ?", period.From, period.To)
	}
	err := tx.
		Select("COALESCE(" + orderUserAlias + ".channel_code, '') AS channel_code, " +
			"COALESCE(SUM(" + orderAlias + ".amount), 0) AS amount").
		Group(orderUserAlias + ".channel_code").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	result := make(map[string]float64, len(rows))
	for _, row := range rows {
		code := normalizeChannelCode(row.ChannelCode)
		if code == "" {
			continue
		}
		result[code] += row.Amount
	}
	return result, nil
}

// channelAmountRow 业务员编码维度的金额行
type channelAmountRow struct {
	ChannelCode string
	Amount      float64
}

// normalizeChannelCode 归一化业务库回传的业务员编码，去首尾空白以对齐主库业务员记录
func normalizeChannelCode(code string) string {
	return strings.TrimSpace(code)
}

// userJoin 下单用户的左连接（订单表与用户表同处业务库，可直接联查）
// 关联表已被命名为别名，连接与条件只能引用别名
func (r *RechargeRepository) userJoin() string {
	user := r.Quote(biz.User{}.TableName())
	return "LEFT JOIN " + user + " AS " + orderUserAlias + " ON " +
		orderUserAlias + ".id = " + orderAlias + ".user_id"
}
