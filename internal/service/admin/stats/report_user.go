package stats

import (
	"context"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// UserReportRow 用户统计（推广后台用户列表）行：每用户每日一行，直接取宽表当日值，
// 库存/余额为当日快照（未固化 null），用户盈亏=当日总充值−库存−提货−余额−福利
type UserReportRow struct {
	Date           string   `json:"date" gorm:"column:stat_date"`
	UserID         int64    `json:"user_id" gorm:"column:user_id"`
	Nickname       string   `json:"nickname" gorm:"column:nickname"`
	Avatar         string   `json:"avatar" gorm:"column:avatar"`
	Country        string   `json:"country" gorm:"column:country"`
	UserType       int      `json:"user_type" gorm:"column:user_type"`
	IsAgent        int      `json:"is_agent" gorm:"column:is_agent"`
	ParentID       int64    `json:"parent_id" gorm:"column:parent_id"`
	RechargeAmount float64  `json:"recharge_amount" gorm:"column:recharge_amount"`
	RechargeCoin   float64  `json:"recharge_coin" gorm:"column:recharge_coin"`
	RechargeCard   float64  `json:"recharge_card" gorm:"column:recharge_card"`
	RechargeSkin   float64  `json:"recharge_skin" gorm:"column:recharge_skin"`
	RechargeAdmin  float64  `json:"recharge_admin" gorm:"column:recharge_admin"`
	WelfareFreeBox float64  `json:"welfare_free_box" gorm:"column:welfare_free_box"`
	WelfareRoll    float64  `json:"welfare_roll" gorm:"column:welfare_roll"`
	WelfareGrant   float64  `json:"welfare_admin_grant" gorm:"column:welfare_admin_grant"`
	BonusPromo     float64  `json:"recharge_bonus_promo" gorm:"column:recharge_bonus_promo"`
	BonusMethod    float64  `json:"recharge_bonus_method" gorm:"column:recharge_bonus_method"`
	WelfareTotal   float64  `json:"welfare_total" gorm:"-"`
	InventoryEnd   *float64 `json:"inventory_end" gorm:"column:inventory_end"`
	BalanceEnd     *float64 `json:"balance_end" gorm:"column:balance_end"`
	PickupAmount   float64  `json:"pickup_amount" gorm:"column:pickup_amount"`
	ProfitLoss     *float64 `json:"profit_loss" gorm:"-"`
	JoinTime       string   `json:"join_time" gorm:"column:join_time"`
	LoginTime      string   `json:"login_time" gorm:"column:login_time"`
}

// UserReportService 推广后台用户统计服务：宽表 user×date 明细行分页
type UserReportService struct {
	service.IService[biz.StatUserDaily]
	StatReportShared
}

// NewUserReportService 创建用户统计服务实例
func NewUserReportService(repo *repoStats.StatReportRepository) *UserReportService {
	return &UserReportService{
		IService:         service.NewService[biz.StatUserDaily](repo),
		StatReportShared: newStatReportShared(repo),
	}
}

// userReportRowCond 只统计普通用户：共享条件剔主播，再剔代理（当前 is_agent 与建行时点冻结为代理的行），
// 代理数值归「代理统计新」页；不提供类型筛选，与主后台用户统计口径一致
const userReportRowCond = repoStats.UserRowCond + " AND IFNULL(u.`is_agent`, 0) = 0 AND d.`user_type` <> 3"

// userReportJoin 在国家名表关联出注册 IP 定位的国家，中文名优先、缺失回落英文名再回落原_name
var userReportJoin = statJoin +
	" LEFT JOIN `" + biz.CountryAll{}.TableName() + "` ca ON ca.`id` = u.`country_id`"

// userReportSelect 明细行 SELECT：当日金额/计数直接取宽表列，快照未固化置 null
func userReportSelect() string {
	return "DATE_FORMAT(d.`stat_date`, '%Y-%m-%d') AS `stat_date`, d.`user_id`, " +
		"IFNULL(u.`nickname`, '') AS `nickname`, IFNULL(u.`avatar`, '') AS `avatar`, " +
		"COALESCE(NULLIF(ca.`name_zh`, ''), NULLIF(ca.`name_en`, ''), ca.`name`, '') AS `country`, " +
		"IFNULL(u.`type`, 1) AS `user_type`, IFNULL(u.`is_agent`, 0) AS `is_agent`, IFNULL(u.`parent_id`, 0) AS `parent_id`, " +
		"d.`recharge_amount`, d.`recharge_coin`, d.`recharge_card`, d.`recharge_skin`, d.`recharge_admin`, " +
		"d.`welfare_free_box`, d.`welfare_roll`, d.`welfare_admin_grant`, d.`recharge_bonus_promo`, d.`recharge_bonus_method`, " +
		"d.`pickup_amount`, " +
		"CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`balance_end` END AS `balance_end`, " +
		"CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`inventory_end` END AS `inventory_end`, " +
		"DATE_FORMAT(u.`join_time`, '%Y-%m-%d %H:%i:%s') AS `join_time`, " +
		"DATE_FORMAT(u.`login_time`, '%Y-%m-%d %H:%i:%s') AS `login_time`"
}

// applyUser 普通用户基础条件 + 检索
func (f *ReportFilter) applyUser(w *condWriter) {
	f.applyBase(w)
	w.add(userReportRowCond)
	if f.userID > 0 {
		w.add("d.`user_id` = ?", f.userID)
	}
	if f.nickname != "" {
		w.add("u.`nickname` LIKE ?", "%"+escapeLike(f.nickname)+"%")
	}
}

// UserList 用户×日明细行分页 + 总计（summary），口径与导出共用
func (s *UserReportService) UserList(ctx context.Context, f *ReportFilter) ([]UserReportRow, int64, *UserReportRow, error) {
	base := &condWriter{}
	f.applyUser(base)
	where := strings.Join(base.conds, " AND ")

	var total int64
	if err := s.db().WithContext(ctx).Raw(
		"SELECT COUNT(*) FROM `"+statDailyTable+"` d "+userReportJoin+" WHERE "+where,
		base.args...).Scan(&total).Error; err != nil {
		return nil, 0, nil, err
	}
	if total == 0 {
		return nil, 0, nil, nil
	}

	sql := "SELECT " + userReportSelect() + " FROM `" + statDailyTable + "` d " + userReportJoin +
		" WHERE " + where + " ORDER BY " + userReportOrderSQL(f.sortField, f.sortOrder)
	listArgs := base.args
	if f.limit > 0 {
		sql += " LIMIT ? OFFSET ?"
		listArgs = append(append([]any{}, base.args...), f.limit, (f.page-1)*f.limit)
	}
	var rows []UserReportRow
	if err := s.db().WithContext(ctx).Raw(sql, listArgs...).Scan(&rows).Error; err != nil {
		return nil, 0, nil, err
	}
	for i := range rows {
		finalizeUserRow(&rows[i])
	}

	summary, err := s.summary(ctx, f, where, base.args)
	if err != nil {
		return nil, 0, nil, err
	}
	return rows, total, summary, nil
}

// summary 合计行：金额列按区间全部日行累计求和；快照列为区间最后一个统计日的行合计（该日存在未固化行时置 null）
func (s *UserReportService) summary(ctx context.Context, _ *ReportFilter, where string, args []any) (*UserReportRow, error) {
	var t UserReportRow
	sumSQL := "SELECT COALESCE(SUM(d.`recharge_amount`), 0) AS `recharge_amount`, " +
		"COALESCE(SUM(d.`recharge_coin`), 0) AS `recharge_coin`, " +
		"COALESCE(SUM(d.`recharge_card`), 0) AS `recharge_card`, " +
		"COALESCE(SUM(d.`recharge_skin`), 0) AS `recharge_skin`, " +
		"COALESCE(SUM(d.`recharge_admin`), 0) AS `recharge_admin`, " +
		"COALESCE(SUM(d.`welfare_free_box`), 0) AS `welfare_free_box`, " +
		"COALESCE(SUM(d.`welfare_roll`), 0) AS `welfare_roll`, " +
		"COALESCE(SUM(d.`welfare_admin_grant`), 0) AS `welfare_admin_grant`, " +
		"COALESCE(SUM(d.`recharge_bonus_promo`), 0) AS `recharge_bonus_promo`, " +
		"COALESCE(SUM(d.`recharge_bonus_method`), 0) AS `recharge_bonus_method`, " +
		"COALESCE(SUM(d.`pickup_amount`), 0) AS `pickup_amount` " +
		"FROM `" + statDailyTable + "` d " + statJoin + " WHERE " + where
	if err := s.db().WithContext(ctx).Raw(sumSQL, args...).Scan(&t).Error; err != nil {
		return nil, err
	}

	var snap struct {
		BalanceEnd   *float64 `gorm:"column:balance_end"`
		InventoryEnd *float64 `gorm:"column:inventory_end"`
		Pending      int64    `gorm:"column:pending"`
	}
	var lastDay string
	if err := s.db().WithContext(ctx).Raw(
		"SELECT MAX(d.`stat_date`) FROM `"+statDailyTable+"` d "+statJoin+" WHERE "+where,
		args...).Scan(&lastDay).Error; err != nil {
		return nil, err
	}
	if lastDay != "" {
		snapSQL := "SELECT SUM(CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`balance_end` END) AS `balance_end`, " +
			"SUM(CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`inventory_end` END) AS `inventory_end`, " +
			"COUNT(CASE WHEN d.`finalized_at` IS NULL THEN 1 END) AS `pending` " +
			"FROM `" + statDailyTable + "` d " + statJoin + " WHERE " + where + " AND d.`stat_date` = ?"
		if err := s.db().WithContext(ctx).Raw(snapSQL, append(append([]any{}, args...), lastDay)...).Scan(&snap).Error; err != nil {
			return nil, err
		}
	}
	if snap.Pending > 0 {
		snap.BalanceEnd = nil
		snap.InventoryEnd = nil
	}
	t.BalanceEnd = round2p(snap.BalanceEnd)
	t.InventoryEnd = round2p(snap.InventoryEnd)
	t.WelfareTotal = round2(t.WelfareFreeBox + t.WelfareRoll + t.WelfareGrant + t.BonusPromo + t.BonusMethod)
	for _, p := range []*float64{&t.RechargeAmount, &t.RechargeCoin, &t.RechargeCard, &t.RechargeSkin,
		&t.RechargeAdmin, &t.WelfareFreeBox, &t.WelfareRoll, &t.WelfareGrant, &t.BonusPromo, &t.BonusMethod, &t.PickupAmount} {
		*p = round2(*p)
	}
	return &t, nil
}

// finalizeUserRow 派生：福利合计、用户盈亏（快照未固化 null 时盈亏 null）
func finalizeUserRow(r *UserReportRow) {
	r.WelfareTotal = round2(r.WelfareFreeBox + r.WelfareRoll + r.WelfareGrant + r.BonusPromo + r.BonusMethod)
	for _, p := range []*float64{&r.RechargeAmount, &r.RechargeCoin, &r.RechargeCard, &r.RechargeSkin,
		&r.RechargeAdmin, &r.WelfareFreeBox, &r.WelfareRoll, &r.WelfareGrant, &r.BonusPromo, &r.BonusMethod, &r.PickupAmount} {
		*p = round2(*p)
	}
	r.BalanceEnd = round2p(r.BalanceEnd)
	r.InventoryEnd = round2p(r.InventoryEnd)
	if r.BalanceEnd == nil || r.InventoryEnd == nil {
		r.ProfitLoss = nil
		return
	}
	v := round2(r.RechargeAmount + r.RechargeAdmin - *r.InventoryEnd - r.PickupAmount - *r.BalanceEnd - r.WelfareTotal)
	r.ProfitLoss = &v
}

// userReportOrderSQL 排序白名单（Excel：支持充值/后台充值/提货/库存/余额/用户盈亏/注册与最后登录时间排序），
// 默认统计日降序 + 用户托底保证分页稳定
func userReportOrderSQL(sortField, sortOrder string) string {
	order := " DESC"
	if strings.EqualFold(sortOrder, "asc") {
		order = " ASC"
	}
	welfareExpr := "(d.`welfare_free_box` + d.`welfare_roll` + d.`welfare_admin_grant` + d.`recharge_bonus_promo` + d.`recharge_bonus_method`)"
	switch sortField {
	case "recharge_amount", "recharge_coin", "recharge_card", "recharge_skin", "recharge_admin", "pickup_amount":
		return "`" + sortField + "`" + order + ", d.`stat_date` DESC, d.`user_id` DESC"
	case "welfare_total":
		return welfareExpr + order + ", d.`stat_date` DESC, d.`user_id` DESC"
	case "profit_loss":
		return "(d.`recharge_amount` + d.`recharge_admin` - d.`inventory_end` - d.`pickup_amount` - d.`balance_end` - " + welfareExpr + ")" + order + ", d.`stat_date` DESC, d.`user_id` DESC"
	case "inventory_end", "balance_end":
		return "`" + sortField + "` IS NULL, `" + sortField + "`" + order + ", d.`stat_date` DESC, d.`user_id` DESC"
	case "user_id":
		return "d.`user_id`" + order + ", d.`stat_date` DESC"
	case "date":
		return "d.`stat_date`" + order + ", d.`user_id` DESC"
	case "join_time", "login_time":
		return "u.`" + sortField + "`" + order + ", d.`stat_date` DESC, d.`user_id` DESC"
	}
	return "d.`stat_date` DESC, d.`user_id` DESC"
}

// escapeLike 转义 LIKE 通配符，防用户输入中的 % 与 _ 改变匹配语义
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "%", "\\%")
	s = strings.ReplaceAll(s, "_", "\\_")
	return s
}
