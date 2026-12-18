package stats

import (
	"context"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
)

// AgentDailyRow 代理统计（推广后台）代理×日明细行，口径复刻主后台 statistics/stat/Agent：
// 今日充值=真实充值+后台充值+后台奖励发放，代理消费统计=开箱+对战+汰换+升级；
// 今日下级用户充值取当日新增下级的当日充值（sub_new_recharge_amount），下级总数与库存为当日快照，库存未固化置 null
type AgentDailyRow struct {
	Date           string   `json:"date" gorm:"column:date"`
	UserID         int64    `json:"user_id" gorm:"column:user_id"`
	Nickname       string   `json:"nickname" gorm:"column:nickname"`
	JoinTime       string   `json:"join_time" gorm:"column:join_time"`
	RechargeTotal  float64  `json:"recharge_total" gorm:"column:recharge_total"`
	ConsumeTotal   float64  `json:"consume_total" gorm:"column:consume_total"`
	InventoryEnd   *float64 `json:"inventory_end" gorm:"column:inventory_end"`
	PickupAmount   float64  `json:"pickup_amount" gorm:"column:pickup_amount"`
	ReturnAmount   float64  `json:"return_amount" gorm:"column:return_amount"`
	SubUserCount   int64    `json:"sub_user_count" gorm:"column:sub_user_count"`
	SubRecharge    float64  `json:"sub_recharge_amount" gorm:"column:sub_recharge_amount"`
	SubTotalCount  int64    `json:"sub_total_count" gorm:"column:sub_total_count"`
	RewardToday    float64  `json:"reward_today" gorm:"column:reward_today"`
	SubRechargeCum float64  `json:"sub_recharge_cum" gorm:"-"` // 下级用户总充值：该代理截至统计日的日增量累计
	SubAdminCum    float64  `json:"sub_admin_cum" gorm:"-"`    // 下级用户后台充值：该代理截至统计日的日增量累计
	RewardCum      float64  `json:"reward_cum" gorm:"-"`       // 下级总收益：该代理截至统计日的代理分成累计
}

// agentCumDay 累计列的源行：某代理某统计日的三项日增量
type agentCumDay struct {
	AgentID           int64   `gorm:"column:agent_id"`
	Date              string  `gorm:"column:date"`
	SubRechargeAmount float64 `gorm:"column:sub_recharge_amount"`
	SubAdminAmount    float64 `gorm:"column:sub_admin_amount"`
	RewardAmount      float64 `gorm:"column:reward_amount"`
}

// agentCum 某代理截至某统计日的累计列取值
type agentCum struct {
	subRecharge float64 // 下级用户总充值
	subAdmin    float64 // 下级用户后台充值
	reward      float64 // 下级总收益
}

// AgentDailyReportService 推广后台代理统计服务：直读业务库 aa_stat_agent_daily 的代理×日明细 + 区间总计
type AgentDailyReportService struct {
	service.IService[biz.StatAgentDaily]
	repo *repoStats.StatAgentDailyRepository
}

// NewAgentDailyReportService 创建代理统计服务实例
func NewAgentDailyReportService(repo *repoStats.StatAgentDailyRepository) *AgentDailyReportService {
	return &AgentDailyReportService{
		IService: service.NewService[biz.StatAgentDaily](repo),
		repo:     repo,
	}
}

// db 业务库句柄：宽表聚合以原生 SQL 拼装，别名恒定（宽表 d、aa_user u）
func (s *AgentDailyReportService) db() *gorm.DB {
	return s.repo.DB()
}

// 代理日统计的表名与关联（u 取代理昵称与注册时间，同时承载业务员归属列 channel_code）
var (
	agentDailyTable = biz.StatAgentDaily{}.TableName()
	agentDailyJoin  = "LEFT JOIN `" + biz.User{}.TableName() + "` u ON u.`id` = d.`agent_id`"
)

// applyAgent 代理统计基础条件：日期区间、排除机器人、业务员编码（代理自身 aa_user.channel_code）、代理 ID 与昵称检索
// 与三报表 applyBase 的差异在归属列：代理按自身渠道编码归属，不按宽表列，也不附带无渠道兜底
func (f *ReportFilter) applyAgent(w *condWriter) {
	w.add("d.`stat_date` BETWEEN ? AND ?", f.from, f.to)
	w.add(repoStats.BotCond)
	if f.codes != nil {
		w.add("u.`channel_code` IN ?", f.codes)
	}
	if f.userID > 0 {
		w.add("d.`agent_id` = ?", f.userID)
	}
	if f.nickname != "" {
		w.add("u.`nickname` LIKE ?", "%"+escapeLike(f.nickname)+"%")
	}
}

// agentDailySelect 明细行 SELECT：派生列在 SQL 侧合并，库存按固化状态下发（未固化为 null，前端显示 -）
func agentDailySelect() string {
	return "DATE_FORMAT(d.`stat_date`, '%Y-%m-%d') AS `date`, d.`agent_id` AS `user_id`, " +
		"IFNULL(u.`nickname`, '') AS `nickname`, " +
		"DATE_FORMAT(u.`join_time`, '%Y-%m-%d %H:%i:%s') AS `join_time`, " +
		"d.`recharge_amount` + d.`recharge_admin` + d.`welfare_admin_grant` AS `recharge_total`, " +
		"d.`box_amount` + d.`battle_amount` + d.`contract_amount` + d.`upgrade_amount` AS `consume_total`, " +
		"CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`inventory_end` END AS `inventory_end`, " +
		"d.`pickup_amount`, d.`return_amount`, d.`sub_user_count`, " +
		"d.`sub_new_recharge_amount` AS `sub_recharge_amount`, d.`sub_total_count`, " +
		"d.`reward_amount` AS `reward_today`"
}

// agentOrderSQL 排序白名单：派生列与改名口径按底层表达式排序，非法字段回落默认序（统计日 + 当日贡献 + 代理托底）
func agentOrderSQL(sortField, sortOrder string) string {
	order := " DESC"
	if strings.EqualFold(sortOrder, "asc") {
		order = " ASC"
	}
	tail := ", d.`stat_date` DESC, d.`agent_id` DESC"
	switch sortField {
	case "date":
		return "d.`stat_date`" + order + ", (d.`recharge_amount` + d.`sub_recharge_amount`) DESC, d.`agent_id` DESC"
	case "user_id":
		return "d.`agent_id`" + order + ", d.`stat_date` DESC"
	case "recharge_total":
		return "(d.`recharge_amount` + d.`recharge_admin` + d.`welfare_admin_grant`)" + order + tail
	case "consume_total":
		return "(d.`box_amount` + d.`battle_amount` + d.`contract_amount` + d.`upgrade_amount`)" + order + tail
	case "inventory_end":
		return "d.`inventory_end` IS NULL, d.`inventory_end`" + order + tail
	case "pickup_amount", "return_amount", "sub_user_count", "sub_total_count":
		return "d.`" + sortField + "`" + order + tail
	case "sub_recharge_amount":
		return "d.`sub_new_recharge_amount`" + order + tail
	case "reward_today":
		return "d.`reward_amount`" + order + tail
	}
	return "d.`stat_date` DESC, (d.`recharge_amount` + d.`sub_recharge_amount`) DESC, d.`agent_id` DESC"
}

// AgentList 代理×日明细行分页 + 区间总计（summary），与导出共用同一口径；limit=0 为导出不分页
func (s *AgentDailyReportService) AgentList(ctx context.Context, f *ReportFilter) ([]AgentDailyRow, int64, *AgentDailyRow, error) {
	base := &condWriter{}
	f.applyAgent(base)
	where := strings.Join(base.conds, " AND ")

	var total int64
	if err := s.db().WithContext(ctx).Raw(
		"SELECT COUNT(*) FROM `"+agentDailyTable+"` d "+agentDailyJoin+" WHERE "+where,
		base.args...).Scan(&total).Error; err != nil {
		return nil, 0, nil, err
	}
	if total == 0 {
		return nil, 0, nil, nil
	}

	sql := "SELECT " + agentDailySelect() + " FROM `" + agentDailyTable + "` d " + agentDailyJoin +
		" WHERE " + where + " ORDER BY " + agentOrderSQL(f.sortField, f.sortOrder)
	listArgs := base.args
	if f.limit > 0 {
		sql += " LIMIT ? OFFSET ?"
		listArgs = append(append([]any{}, base.args...), f.limit, (f.page-1)*f.limit)
	}
	var rows []AgentDailyRow
	if err := s.db().WithContext(ctx).Raw(sql, listArgs...).Scan(&rows).Error; err != nil {
		return nil, 0, nil, err
	}
	if err := s.fillCum(ctx, rows, f.to); err != nil {
		return nil, 0, nil, err
	}
	for i := range rows {
		finalizeAgentRow(&rows[i])
	}

	summary, err := s.summary(ctx, f, where, base.args)
	if err != nil {
		return nil, 0, nil, err
	}
	return rows, total, summary, nil
}

// fillCum 补齐明细行的累计列：按代理逐日累加该统计日及之前的日增量
// 累计取全历史而非筛选区间，与主后台 dailyDisplay 同口径；一次取回当页代理的逐日增量再内存累加，避免逐行子查询
func (s *AgentDailyReportService) fillCum(ctx context.Context, rows []AgentDailyRow, to string) error {
	if len(rows) == 0 {
		return nil
	}
	ids := distinctAgentIDs(rows)
	var days []agentCumDay
	if err := s.db().WithContext(ctx).Raw(
		"SELECT `agent_id`, DATE_FORMAT(`stat_date`, '%Y-%m-%d') AS `date`, "+
			"`sub_recharge_amount`, `sub_admin_amount`, `reward_amount` FROM `"+agentDailyTable+"` "+
			"WHERE `agent_id` IN ? AND `stat_date` <= ? ORDER BY `agent_id`, `stat_date`",
		ids, to).Scan(&days).Error; err != nil {
		return err
	}

	// 已按代理与日期升序，逐日滚动累加即得各统计日的累计值
	cum := make(map[int64]map[string]agentCum, len(ids))
	running := make(map[int64]agentCum, len(ids))
	for _, d := range days {
		cur := running[d.AgentID]
		cur.subRecharge += d.SubRechargeAmount
		cur.subAdmin += d.SubAdminAmount
		cur.reward += d.RewardAmount
		running[d.AgentID] = cur
		if cum[d.AgentID] == nil {
			cum[d.AgentID] = make(map[string]agentCum)
		}
		cum[d.AgentID][d.Date] = cur
	}
	for i := range rows {
		c := cum[rows[i].UserID][rows[i].Date]
		rows[i].SubRechargeCum = round2(c.subRecharge)
		rows[i].SubAdminCum = round2(c.subAdmin)
		rows[i].RewardCum = round2(c.reward)
	}
	return nil
}

// summary 总计行：增量列取筛选区间求和，累计列与快照列取各代理截至区间末日的值（区间求和会把历史重复计入）
func (s *AgentDailyReportService) summary(ctx context.Context, f *ReportFilter, where string, args []any) (*AgentDailyRow, error) {
	var t AgentDailyRow
	sumSQL := "SELECT COALESCE(SUM(d.`recharge_amount` + d.`recharge_admin` + d.`welfare_admin_grant`), 0) AS `recharge_total`, " +
		"COALESCE(SUM(d.`box_amount` + d.`battle_amount` + d.`contract_amount` + d.`upgrade_amount`), 0) AS `consume_total`, " +
		"COALESCE(SUM(d.`pickup_amount`), 0) AS `pickup_amount`, " +
		"COALESCE(SUM(d.`return_amount`), 0) AS `return_amount`, " +
		"COALESCE(SUM(d.`sub_user_count`), 0) AS `sub_user_count`, " +
		"COALESCE(SUM(d.`sub_new_recharge_amount`), 0) AS `sub_recharge_amount`, " +
		"COALESCE(SUM(d.`reward_amount`), 0) AS `reward_today` " +
		"FROM `" + agentDailyTable + "` d " + agentDailyJoin + " WHERE " + where
	if err := s.db().WithContext(ctx).Raw(sumSQL, args...).Scan(&t).Error; err != nil {
		return nil, err
	}

	var lastDay string
	if err := s.db().WithContext(ctx).Raw(
		"SELECT IFNULL(DATE_FORMAT(MAX(d.`stat_date`), '%Y-%m-%d'), '') FROM `"+agentDailyTable+"` d "+agentDailyJoin+" WHERE "+where,
		args...).Scan(&lastDay).Error; err != nil {
		return nil, err
	}

	// 区间内出现过的代理集合（与主后台取 DISTINCT agent_id 一致），累计与快照均以该集合为准
	var agentIDs []int64
	if err := s.db().WithContext(ctx).Raw(
		"SELECT DISTINCT d.`agent_id` FROM `"+agentDailyTable+"` d "+agentDailyJoin+" WHERE "+where,
		args...).Scan(&agentIDs).Error; err != nil {
		return nil, err
	}
	if len(agentIDs) == 0 {
		return finalizeAgentRow(&t), nil
	}

	var cum struct {
		SubRechargeCum float64 `gorm:"column:sub_recharge_cum"`
		SubAdminCum    float64 `gorm:"column:sub_admin_cum"`
		RewardCum      float64 `gorm:"column:reward_cum"`
	}
	if err := s.db().WithContext(ctx).Raw(
		"SELECT COALESCE(SUM(`sub_recharge_amount`), 0) AS `sub_recharge_cum`, "+
			"COALESCE(SUM(`sub_admin_amount`), 0) AS `sub_admin_cum`, "+
			"COALESCE(SUM(`reward_amount`), 0) AS `reward_cum` FROM `"+agentDailyTable+"` "+
			"WHERE `agent_id` IN ? AND `stat_date` <= ?",
		agentIDs, f.to).Scan(&cum).Error; err != nil {
		return nil, err
	}
	t.SubRechargeCum = round2(cum.SubRechargeCum)
	t.SubAdminCum = round2(cum.SubAdminCum)
	t.RewardCum = round2(cum.RewardCum)

	// 快照列取各代理区间末日（≤ to 的最后一行）值再求和；末日存在未固化行时库存整体置 null
	var snap struct {
		SubTotalCount int64    `gorm:"column:sub_total_count"`
		InventoryEnd  *float64 `gorm:"column:inventory_end"`
	}
	if err := s.db().WithContext(ctx).Raw(
		"SELECT COALESCE(SUM(d.`sub_total_count`), 0) AS `sub_total_count`, "+
			"COALESCE(SUM(CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`inventory_end` ELSE 0 END), 0) AS `inventory_end` "+
			"FROM `"+agentDailyTable+"` d JOIN (SELECT `agent_id`, MAX(`stat_date`) AS `stat_date` FROM `"+agentDailyTable+"` "+
			"WHERE `agent_id` IN ? AND `stat_date` <= ? GROUP BY `agent_id`) last ON last.`agent_id` = d.`agent_id` AND last.`stat_date` = d.`stat_date`",
		agentIDs, f.to).Scan(&snap).Error; err != nil {
		return nil, err
	}
	t.SubTotalCount = snap.SubTotalCount
	t.InventoryEnd = round2p(snap.InventoryEnd)

	if lastDay != "" {
		var pending int64
		if err := s.db().WithContext(ctx).Raw(
			"SELECT COUNT(CASE WHEN d.`finalized_at` IS NULL THEN 1 END) FROM `"+agentDailyTable+"` d "+agentDailyJoin+
				" WHERE "+where+" AND d.`stat_date` = ?",
			append(append([]any{}, args...), lastDay)...).Scan(&pending).Error; err != nil {
			return nil, err
		}
		if pending > 0 {
			t.InventoryEnd = nil
		}
	}

	return finalizeAgentRow(&t), nil
}

// finalizeAgentRow 金额两位小数，null 快照保持 null（明细与总计共用）
func finalizeAgentRow(r *AgentDailyRow) *AgentDailyRow {
	for _, p := range []*float64{&r.RechargeTotal, &r.ConsumeTotal, &r.PickupAmount, &r.ReturnAmount,
		&r.SubRecharge, &r.RewardToday, &r.SubRechargeCum, &r.SubAdminCum, &r.RewardCum} {
		*p = round2(*p)
	}
	r.InventoryEnd = round2p(r.InventoryEnd)
	return r
}

// distinctAgentIDs 明细行的代理 ID 去重集合（保持首次出现顺序）
func distinctAgentIDs(rows []AgentDailyRow) []int64 {
	seen := make(map[int64]struct{}, len(rows))
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		if _, ok := seen[r.UserID]; ok {
			continue
		}
		seen[r.UserID] = struct{}{}
		ids = append(ids, r.UserID)
	}
	return ids
}
