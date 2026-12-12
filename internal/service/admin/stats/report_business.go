package stats

import (
	"context"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// BusinessDailyRow 经营日报（推广后台）按日行：剔除主播口径按 userRowCond，
// 充值金额父级为三渠道全量含主播；余额/库存为当日 24:00 快照，未固化时为 null 不展示
type BusinessDailyRow struct {
	Date           string   `json:"date" gorm:"column:date"`
	NewUsers       int64    `json:"new_users" gorm:"column:new_users"`
	NewPaid        int64    `json:"new_paid" gorm:"column:new_paid"`
	NewPlayers     int64    `json:"new_players" gorm:"column:new_players"`
	CompleteRate   *float64 `json:"complete_rate" gorm:"-"`
	PayRate        *float64 `json:"pay_rate" gorm:"-"`
	ActiveUsers    int64    `json:"active_users" gorm:"column:active_users"`
	RechargeUsers  int64    `json:"recharge_users" gorm:"column:recharge_users"`
	RechargeAmount float64  `json:"recharge_amount" gorm:"column:recharge_amount"`
	RechargeCoin   float64  `json:"recharge_coin" gorm:"column:recharge_coin"`
	RechargeCard   float64  `json:"recharge_card" gorm:"column:recharge_card"`
	RechargeSkin   float64  `json:"recharge_skin" gorm:"column:recharge_skin"`
	RechargeAdmin  float64  `json:"recharge_admin" gorm:"column:recharge_admin"`
	BalanceEnd     *float64 `json:"balance_end" gorm:"column:balance_end"`
	InventoryEnd   *float64 `json:"inventory_end" gorm:"column:inventory_end"`
	PickupAmount   float64  `json:"pickup_amount" gorm:"column:pickup_amount"`

	TotalRows     int64 `json:"-" gorm:"column:total_rows"`
	FinalizedRows int64 `json:"-" gorm:"column:finalized_rows"`
}

// BusinessReportService 推广后台经营日报服务：按日聚合 aa_stat_user_daily
type BusinessReportService struct {
	service.IService[biz.StatUserDaily]
	StatReportShared
}

// NewBusinessReportService 创建经营日报服务实例
func NewBusinessReportService(repo *repoStats.StatReportRepository) *BusinessReportService {
	return &BusinessReportService{
		IService:         service.NewService[biz.StatUserDaily](repo),
		StatReportShared: newStatReportShared(repo),
	}
}

// businessDailySelect 按日聚合的 SELECT 片段（行查询、总计与导出共用同一口径）
func businessDailySelect() string {
	rc := repoStats.UserRowCond
	return "DATE_FORMAT(d.`stat_date`, '%Y-%m-%d') AS `date`, " +
		"COUNT(DISTINCT CASE WHEN d.`is_new` = 1 AND " + rc + " THEN d.`user_id` END) AS `new_users`, " +
		"COUNT(DISTINCT CASE WHEN d.`is_new` = 1 AND d.`recharge_amount` + d.`recharge_admin` > 0 AND " + rc + " THEN d.`user_id` END) AS `new_paid`, " +
		"COUNT(DISTINCT CASE WHEN d.`is_new` = 1 AND (d.`box_amount` > 0 OR d.`freebox_orders` > 0 OR d.`battle_amount` > 0 OR d.`contract_amount` > 0 OR d.`upgrade_amount` > 0) AND " + rc + " THEN d.`user_id` END) AS `new_players`, " +
		"COUNT(DISTINCT CASE WHEN d.`is_active` = 1 AND " + rc + " THEN d.`user_id` END) AS `active_users`, " +
		"COUNT(DISTINCT CASE WHEN d.`recharge_amount` + d.`recharge_admin` > 0 AND " + rc + " THEN d.`user_id` END) AS `recharge_users`, " +
		"COALESCE(SUM(d.`recharge_amount`), 0) AS `recharge_amount`, " +
		"COALESCE(SUM(d.`recharge_coin`), 0) AS `recharge_coin`, " +
		"COALESCE(SUM(d.`recharge_card`), 0) AS `recharge_card`, " +
		"COALESCE(SUM(d.`recharge_skin`), 0) AS `recharge_skin`, " +
		"COALESCE(SUM(CASE WHEN " + rc + " THEN d.`recharge_admin` ELSE 0 END), 0) AS `recharge_admin`, " +
		"COALESCE(SUM(CASE WHEN " + rc + " THEN d.`balance_end` ELSE 0 END), 0) AS `balance_end`, " +
		"COALESCE(SUM(CASE WHEN " + rc + " THEN d.`inventory_end` ELSE 0 END), 0) AS `inventory_end`, " +
		"COALESCE(SUM(CASE WHEN " + rc + " THEN d.`pickup_amount` ELSE 0 END), 0) AS `pickup_amount`, " +
		"COUNT(CASE WHEN " + rc + " THEN 1 END) AS `total_rows`, " +
		"COUNT(CASE WHEN " + rc + " AND d.`finalized_at` IS NOT NULL THEN 1 END) AS `finalized_rows`"
}

// List 按日行分页查询 + 总计行（summary），与导出共用聚合口径
func (s *BusinessReportService) DailyList(ctx context.Context, f *ReportFilter) ([]BusinessDailyRow, int64, *BusinessDailyRow, error) {
	base := &condWriter{}
	f.applyBase(base)

	var total int64
	if err := s.db().WithContext(ctx).Raw(
		"SELECT COUNT(DISTINCT d.`stat_date`) FROM `"+statDailyTable+"` d "+statJoin+" WHERE "+strings.Join(base.conds, " AND "),
		base.args...).Scan(&total).Error; err != nil {
		return nil, 0, nil, err
	}

	rows, err := s.aggregate(ctx, f, base, true)
	if err != nil {
		return nil, 0, nil, err
	}

	// 总计：人数列为按日值区间累计（不跨日去重），金额为区间求和，快照取区间末日，比率为合并计算
	sumBase := &condWriter{}
	f.applyBase(sumBase)
	sumRows, err := s.aggregate(ctx, f, sumBase, false)
	if err != nil {
		return nil, 0, nil, err
	}
	var summary *BusinessDailyRow
	if len(sumRows) > 0 {
		summary = businessTotals(sumRows)
		balance, inventory, err := s.SnapshotTotals(ctx, f)
		if err != nil {
			return nil, 0, nil, err
		}
		summary.BalanceEnd = balance
		summary.InventoryEnd = inventory
	}
	return rows, total, summary, nil
}

// Export 全区间按日行（不分页）+ 总计行，供 CSV 导出
func (s *BusinessReportService) Export(ctx context.Context, f *ReportFilter) ([]BusinessDailyRow, *BusinessDailyRow, error) {
	base := &condWriter{}
	f.applyBase(base)
	rows, err := s.aggregate(ctx, f, base, false)
	if err != nil {
		return nil, nil, err
	}
	var summary *BusinessDailyRow
	if len(rows) > 0 {
		summary = businessTotals(rows)
		balance, inventory, err := s.SnapshotTotals(ctx, f)
		if err != nil {
			return nil, nil, err
		}
		summary.BalanceEnd = balance
		summary.InventoryEnd = inventory
	}
	return rows, summary, nil
}

// aggregate 执行按日聚合；paged=true 时按分页截取，否则取全区间（总计与导出）
func (s *BusinessReportService) aggregate(ctx context.Context, f *ReportFilter, base *condWriter, paged bool) ([]BusinessDailyRow, error) {
	order := businessOrderSQL(f.sortField, f.sortOrder)
	sql := "SELECT " + businessDailySelect() + " FROM `" + statDailyTable + "` d " + statJoin +
		" WHERE " + strings.Join(base.conds, " AND ") + " GROUP BY d.`stat_date` ORDER BY " + order
	args := append([]any{}, base.args...)
	if paged && f.limit > 0 {
		sql += " LIMIT ? OFFSET ?"
		args = append(args, f.limit, (f.page-1)*f.limit)
	}
	var rows []BusinessDailyRow
	if err := s.db().WithContext(ctx).Raw(sql, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		finalizeBusinessRow(&rows[i])
	}
	return rows, nil
}

// finalizeBusinessRow 快照未固化置 null 并计算完牌率 / 付费率（分母为 0 时置 null 显示为 -）
func finalizeBusinessRow(r *BusinessDailyRow) {
	if r.TotalRows > r.FinalizedRows {
		r.BalanceEnd = nil
		r.InventoryEnd = nil
	} else {
		r.BalanceEnd = round2p(r.BalanceEnd)
		r.InventoryEnd = round2p(r.InventoryEnd)
	}
	r.CompleteRate = rateP(r.NewPlayers, r.NewUsers)
	r.PayRate = rateP(r.NewPaid, r.NewUsers)
	r.RechargeAmount = round2(r.RechargeAmount)
	r.RechargeCoin = round2(r.RechargeCoin)
	r.RechargeCard = round2(r.RechargeCard)
	r.RechargeSkin = round2(r.RechargeSkin)
	r.RechargeAdmin = round2(r.RechargeAdmin)
	r.PickupAmount = round2(r.PickupAmount)
}

// businessTotals 日行集合的总计行：人数累计、金额求和、快照由调用方按区间末日补齐
func businessTotals(daily []BusinessDailyRow) *BusinessDailyRow {
	t := &BusinessDailyRow{Date: "总计"}
	for _, r := range daily {
		t.NewUsers += r.NewUsers
		t.NewPaid += r.NewPaid
		t.NewPlayers += r.NewPlayers
		t.ActiveUsers += r.ActiveUsers
		t.RechargeUsers += r.RechargeUsers
		t.RechargeAmount += r.RechargeAmount
		t.RechargeCoin += r.RechargeCoin
		t.RechargeCard += r.RechargeCard
		t.RechargeSkin += r.RechargeSkin
		t.RechargeAdmin += r.RechargeAdmin
		t.PickupAmount += r.PickupAmount
	}
	t.TotalRows = 1
	t.FinalizedRows = 1
	t.CompleteRate = rateP(t.NewPlayers, t.NewUsers)
	t.PayRate = rateP(t.NewPaid, t.NewUsers)
	t.RechargeAmount = round2(t.RechargeAmount)
	t.RechargeCoin = round2(t.RechargeCoin)
	t.RechargeCard = round2(t.RechargeCard)
	t.RechargeSkin = round2(t.RechargeSkin)
	t.RechargeAdmin = round2(t.RechargeAdmin)
	t.PickupAmount = round2(t.PickupAmount)
	return t
}

// SnapshotTotals 总计行的余额/库存快照：取筛选区间内最后一个统计日的剔除主播口径合计；
// 末日存在未固化行时返回 null（与日行一致）
func (s *BusinessReportService) SnapshotTotals(ctx context.Context, f *ReportFilter) (balance, inventory *float64, err error) {
	rc := repoStats.UserRowCond
	base := &condWriter{}
	f.applyBase(base)
	where := strings.Join(base.conds, " AND ")

	var lastDay string
	if err := s.db().WithContext(ctx).Raw(
		"SELECT MAX(d.`stat_date`) FROM `"+statDailyTable+"` d "+statJoin+" WHERE "+where,
		base.args...).Scan(&lastDay).Error; err != nil {
		return nil, nil, err
	}
	if lastDay == "" {
		return nil, nil, nil
	}

	var row struct {
		BalanceEnd   *float64 `gorm:"column:balance_end"`
		InventoryEnd *float64 `gorm:"column:inventory_end"`
		Pending      int64    `gorm:"column:pending"`
	}
	sql := "SELECT COALESCE(SUM(CASE WHEN " + rc + " THEN d.`balance_end` ELSE 0 END), 0) AS `balance_end`, " +
		"COALESCE(SUM(CASE WHEN " + rc + " THEN d.`inventory_end` ELSE 0 END), 0) AS `inventory_end`, " +
		"COUNT(CASE WHEN " + rc + " AND d.`finalized_at` IS NULL THEN 1 END) AS `pending` " +
		"FROM `" + statDailyTable + "` d " + statJoin + " WHERE " + where + " AND d.`stat_date` = ?"
	if err := s.db().WithContext(ctx).Raw(sql, append(append([]any{}, base.args...), lastDay[:10])...).Scan(&row).Error; err != nil {
		return nil, nil, err
	}
	if row.Pending > 0 || row.BalanceEnd == nil {
		return nil, nil, nil
	}
	return round2p(row.BalanceEnd), round2p(row.InventoryEnd), nil
}

// businessOrderSQL 排序白名单：命中聚合别名列按别名倒/正序，日期列与非法字段按日期排序兜底
func businessOrderSQL(sortField, sortOrder string) string {
	order := " DESC"
	if strings.EqualFold(sortOrder, "asc") {
		order = " ASC"
	}
	switch sortField {
	case "new_users", "new_paid", "new_players", "active_users", "recharge_users",
		"recharge_amount", "recharge_coin", "recharge_card", "recharge_skin",
		"recharge_admin", "balance_end", "inventory_end", "pickup_amount":
		return "`" + sortField + "`" + order + ", `date` DESC"
	}
	return "`date`" + order
}
