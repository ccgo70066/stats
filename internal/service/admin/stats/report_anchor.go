package stats

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// AnchorReportRow 主播统计（推广后台）行：每个主播每天一行，充值/消费/提货/下级充值/受益为当日值，
// 下级树与分佣累计列为截至当日口径，库存为当日快照（未固化 null）
type AnchorReportRow struct {
	Date              string   `json:"date" gorm:"column:stat_date"`
	UserID            int64    `json:"user_id" gorm:"column:user_id"`
	Nickname          string   `json:"nickname" gorm:"column:nickname"`
	Avatar            string   `json:"avatar" gorm:"column:avatar"`
	JoinTime          string   `json:"join_time" gorm:"column:join_time"`
	AnchorTime        string   `json:"anchor_time" gorm:"column:anchor_time"`
	AnchorAdminID     int64    `json:"anchor_admin_id" gorm:"column:anchor_admin_id"`
	AnchorAdminName   string   `json:"anchor_admin_name" gorm:"-"`
	RechargeAmount    float64  `json:"recharge_amount" gorm:"column:recharge_amount"`
	RechargeAdmin     float64  `json:"recharge_admin" gorm:"column:recharge_admin"`
	WelfareGrant      float64  `json:"welfare_admin_grant" gorm:"column:welfare_admin_grant"`
	AnchorInflow      float64  `json:"anchor_inflow" gorm:"-"`
	ConsumeTotal      float64  `json:"consume_total" gorm:"column:consume_total"`
	InventoryEnd      *float64 `json:"inventory_end" gorm:"column:inventory_end"`
	PickupAmount      float64  `json:"pickup_amount" gorm:"column:pickup_amount"`
	ReturnAmount      float64  `json:"return_amount" gorm:"column:return_amount"`
	SubUserCount      int64    `json:"sub_user_count" gorm:"column:sub_user_count"`
	SubDirectNew      int      `json:"sub_direct_new" gorm:"-"`
	SubIndirectNew    int      `json:"sub_indirect_new" gorm:"-"`
	SubRechargeAmount float64  `json:"sub_recharge_amount" gorm:"column:sub_recharge_amount"`
	SubTotalCount     int      `json:"sub_total_count" gorm:"-"`
	SubTotalDirect    int      `json:"sub_total_direct" gorm:"-"`
	SubTotalIndirect  int      `json:"sub_total_indirect" gorm:"-"`
	SubRechargeCum    float64  `json:"sub_recharge_cum" gorm:"-"`
	RewardToday       float64  `json:"reward_today" gorm:"column:reward_today"`
	RewardCum         float64  `json:"reward_cum" gorm:"-"`
	RewardDirectCum   float64  `json:"reward_direct_cum" gorm:"-"`
	RewardIndirectCum float64  `json:"reward_indirect_cum" gorm:"-"`
}

// AnchorReportService 推广后台主播统计服务：宽表 主播×日 明细行 + 截至当日累计补充
type AnchorReportService struct {
	service.IService[biz.StatUserDaily]
	StatReportShared
}

// NewAnchorReportService 创建主播统计服务实例
func NewAnchorReportService(repo *repoStats.StatReportRepository) *AnchorReportService {
	return &AnchorReportService{
		IService:         service.NewService[biz.StatUserDaily](repo),
		StatReportShared: newStatReportShared(repo),
	}
}

// applyAnchor 主播统计条件：基础 + 主播侧行 + ID/昵称检索
func (f *ReportFilter) applyAnchor(w *condWriter) {
	f.applyBase(w)
	w.add(repoStats.AnchorRowCond)
	if f.userID > 0 {
		w.add("d.`user_id` = ?", f.userID)
	}
	if f.nickname != "" {
		w.add("u.`nickname` LIKE ?", "%"+escapeLike(f.nickname)+"%")
	}
}

// anchorDetailSelect 主播×日明细 SELECT：当日列直接取宽表，消费为当日四玩法之和，库存未固化置 null
func anchorDetailSelect() string {
	return "DATE_FORMAT(d.`stat_date`, '%Y-%m-%d') AS `stat_date`, d.`user_id`, " +
		"d.`recharge_amount`, d.`recharge_admin`, d.`welfare_admin_grant`, " +
		"d.`box_amount` + d.`battle_amount` + d.`contract_amount` + d.`upgrade_amount` AS `consume_total`, " +
		"CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`inventory_end` END AS `inventory_end`, " +
		"d.`pickup_amount`, d.`return_amount`, " +
		// 今日新增下级：当日宽表中归属该主播且 is_new=1 的行数（明细行本身即 user×date，用 sub_recharge 之外的当日新增列）
		"d.`sub_recharge_amount`, " +
		"d.`invite_reward_amount` AS `reward_today`"
}

// List 主播×日明细行分页 + 区间总计行
func (s *AnchorReportService) AnchorList(ctx context.Context, f *ReportFilter) ([]AnchorReportRow, int64, *AnchorReportRow, error) {
	base := &condWriter{}
	f.applyAnchor(base)
	where := strings.Join(base.conds, " AND ")

	var total int64
	if err := s.db().WithContext(ctx).Raw(
		"SELECT COUNT(*) FROM `"+statDailyTable+"` d "+statJoin+" WHERE "+where,
		base.args...).Scan(&total).Error; err != nil {
		return nil, 0, nil, err
	}
	if total == 0 {
		return nil, 0, nil, nil
	}

	sql := "SELECT " + anchorDetailSelect() + ", 0 AS `sub_user_count` FROM `" + statDailyTable + "` d " + statJoin +
		" WHERE " + where + " ORDER BY d.`stat_date` DESC, d.`user_id` DESC"
	listArgs := base.args
	if f.limit > 0 {
		sql += " LIMIT ? OFFSET ?"
		listArgs = append(append([]any{}, base.args...), f.limit, (f.page-1)*f.limit)
	}
	var rows []AnchorReportRow
	if err := s.db().WithContext(ctx).Raw(sql, listArgs...).Scan(&rows).Error; err != nil {
		return nil, 0, nil, err
	}
	if err := s.enrich(ctx, rows); err != nil {
		return nil, 0, nil, err
	}

	summary, err := s.summary(ctx, f, where, base.args)
	if err != nil {
		return nil, 0, nil, err
	}
	return rows, total, summary, nil
}

// enrich 按行补充：用户主表信息、授予操作人、当日新增下级、截至当日下级树与累计充值/分佣
func (s *AnchorReportService) enrich(ctx context.Context, rows []AnchorReportRow) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(rows))
	idSet := map[int64]struct{}{}
	minDate, maxDate := "", ""
	for _, r := range rows {
		if _, ok := idSet[r.UserID]; !ok {
			idSet[r.UserID] = struct{}{}
			ids = append(ids, r.UserID)
		}
		if minDate == "" || r.Date < minDate {
			minDate = r.Date
		}
		if r.Date > maxDate {
			maxDate = r.Date
		}
	}

	// 用户主表信息（业务库）
	var users []biz.User
	if err := s.db().WithContext(ctx).Where("id IN ?", ids).Find(&users).Error; err != nil {
		return err
	}
	userByID := make(map[uint]biz.User, len(users))
	adminIDs := make([]uint, 0, len(users))
	for _, u := range users {
		userByID[u.ID] = u
		if u.AnchorAdminID > 0 {
			adminIDs = append(adminIDs, uint(u.AnchorAdminID))
		}
	}

	// 授予操作人昵称（主库 admin 表，跨库补全）
	adminName := map[uint]string{}
	if len(adminIDs) > 0 {
		var admins []model.Admin
		if err := database.DB().WithContext(ctx).Select("id", "nickname").Where("id IN ?", adminIDs).Find(&admins).Error; err != nil {
			return err
		}
		for _, a := range admins {
			adminName[a.ID] = a.Nickname
		}
	}

	// 当日新增下级（宽表 anchor_id 归属，逐日 is_new 计数）
	var subNews []struct {
		AnchorID int64  `gorm:"column:anchor_id"`
		DT       string `gorm:"column:dt"`
		C        int64  `gorm:"column:c"`
	}
	if err := s.db().WithContext(ctx).Raw(
		"SELECT `anchor_id`, DATE_FORMAT(`stat_date`, '%Y-%m-%d') AS dt, COUNT(DISTINCT CASE WHEN `is_new` = 1 THEN `user_id` END) AS c FROM `"+statDailyTable+"`"+
			" WHERE `anchor_id` IN ? AND `stat_date` BETWEEN ? AND ? GROUP BY `anchor_id`, dt",
		ids, minDate, maxDate).Scan(&subNews).Error; err != nil {
		return err
	}
	subNew := make(map[[2]string]int64, len(subNews))
	for _, r := range subNews {
		subNew[[2]string{itoa(r.AnchorID), r.DT}] = r.C
	}

	// 下级树：每主播直接/间接下级的 join 日期有序列表，供逐日二分
	children, err := s.loadUserTree(ctx)
	if err != nil {
		return err
	}
	directDates := make(map[int64][]string, len(ids))
	indirectDates := make(map[int64][]string, len(ids))
	for _, id := range ids {
		direct, indirect := subtreeJoinDates(children, id)
		directDates[id] = direct
		indirectDates[id] = indirect
	}

	// 截至当日累计下级充值：逐主播日序列前缀和
	var subDays []dayAmt
	if err := s.db().WithContext(ctx).Raw(
		"SELECT d.`user_id`, DATE_FORMAT(d.`stat_date`, '%Y-%m-%d') AS dt, d.`sub_recharge_amount` AS s FROM `"+statDailyTable+"` d "+statJoin+
			" WHERE "+repoStats.AnchorRowCond+" AND d.`user_id` IN ? AND d.`stat_date` <= ?",
		ids, maxDate).Order("dt").Scan(&subDays).Error; err != nil {
		return err
	}
	subCum := prefixSum(subDays)

	// 截至当日累计分佣：邀请奖励流水日序列前缀和（总 / 直接）
	type logDay struct {
		UserID int64   `gorm:"column:user_id"`
		DT     string  `gorm:"column:dt"`
		Total  float64 `gorm:"column:total"`
		Direct float64 `gorm:"column:direct"`
	}
	var logDays []logDay
	if err := s.db().WithContext(ctx).Model(new(biz.InviteRechargeLog)).
		Select("l.`user_id`, DATE_FORMAT(l.`create_time`, '%Y-%m-%d') AS dt, COALESCE(SUM(l.`reward_amount`), 0) AS total, "+
			"COALESCE(SUM(CASE WHEN u.`parent_id` = l.`user_id` THEN l.`reward_amount` ELSE 0 END), 0) AS direct").
		Table("`"+biz.InviteRechargeLog{}.TableName()+"` l").
		Joins("LEFT JOIN `"+biz.User{}.TableName()+"` u ON u.`id` = l.`sub_user_id`").
		Where("l.`user_id` IN ? AND DATE(l.`create_time`) <= ?", ids, maxDate).
		Group("l.`user_id`, dt").Order("dt").
		Scan(&logDays).Error; err != nil {
		return err
	}
	rewardTotal := make(map[int64]map[string]float64)
	rewardDirect := make(map[int64]map[string]float64)
	cumT := make(map[int64]float64)
	cumD := make(map[int64]float64)
	for _, r := range logDays {
		cumT[r.UserID] += r.Total
		cumD[r.UserID] += r.Direct
		if rewardTotal[r.UserID] == nil {
			rewardTotal[r.UserID] = map[string]float64{}
			rewardDirect[r.UserID] = map[string]float64{}
		}
		rewardTotal[r.UserID][r.DT] = cumT[r.UserID]
		rewardDirect[r.UserID][r.DT] = cumD[r.UserID]
	}

	for i := range rows {
		r := &rows[i]
		if u, ok := userByID[uint(r.UserID)]; ok {
			r.Nickname = u.Nickname
			r.Avatar = u.Avatar
			r.JoinTime = formatDateTime(u.JoinTime)
			if u.AnchorTime != nil {
				r.AnchorTime = formatDateTime(*u.AnchorTime)
			}
			r.AnchorAdminID = u.AnchorAdminID
			r.AnchorAdminName = adminName[uint(u.AnchorAdminID)]
		}
		r.SubUserCount = subNew[[2]string{itoa(r.UserID), r.Date}]
		r.SubTotalDirect = countLTE(directDates[r.UserID], r.Date)
		r.SubTotalIndirect = countLTE(indirectDates[r.UserID], r.Date)
		r.SubTotalCount = r.SubTotalDirect + r.SubTotalIndirect
		r.SubDirectNew = countEQ(directDates[r.UserID], r.Date)
		r.SubIndirectNew = countEQ(indirectDates[r.UserID], r.Date)
		r.SubRechargeCum = subCum[r.UserID][r.Date]
		rt := rewardTotal[r.UserID][r.Date]
		rd := rewardDirect[r.UserID][r.Date]
		r.RewardCum = rt
		r.RewardDirectCum = rd
		r.RewardIndirectCum = rt - rd
		finalizeAnchorRow(r)
	}
	return nil
}

// finalizeAnchorRow 派生：当日金额两位小数、今日充值合计（后台+真实+后台发放，与主后台 anchor_inflow 同口径）
func finalizeAnchorRow(r *AnchorReportRow) {
	r.RechargeAmount = round2(r.RechargeAmount)
	r.RechargeAdmin = round2(r.RechargeAdmin)
	r.WelfareGrant = round2(r.WelfareGrant)
	r.AnchorInflow = round2(r.RechargeAmount + r.RechargeAdmin + r.WelfareGrant)
	r.ConsumeTotal = round2(r.ConsumeTotal)
	r.PickupAmount = round2(r.PickupAmount)
	r.ReturnAmount = round2(r.ReturnAmount)
	r.SubRechargeAmount = round2(r.SubRechargeAmount)
	r.SubRechargeCum = round2(r.SubRechargeCum)
	r.RewardToday = round2(r.RewardToday)
	r.RewardCum = round2(r.RewardCum)
	r.RewardDirectCum = round2(r.RewardDirectCum)
	r.RewardIndirectCum = round2(r.RewardIndirectCum)
	r.InventoryEnd = round2p(r.InventoryEnd)
}

// summary 区间总计行：当日值列区间累计求和；累计/计数类按日累计求和；库存取区间最后一个统计日合计（未固化 null）
func (s *AnchorReportService) summary(ctx context.Context, f *ReportFilter, where string, args []any) (*AnchorReportRow, error) {
	var t AnchorReportRow
	sumSQL := "SELECT COALESCE(SUM(d.`recharge_amount`), 0) AS `recharge_amount`, " +
		"COALESCE(SUM(d.`recharge_admin`), 0) AS `recharge_admin`, " +
		"COALESCE(SUM(d.`welfare_admin_grant`), 0) AS `welfare_admin_grant`, " +
		"COALESCE(SUM(d.`box_amount` + d.`battle_amount` + d.`contract_amount` + d.`upgrade_amount`), 0) AS `consume_total`, " +
		"COALESCE(SUM(d.`pickup_amount`), 0) AS `pickup_amount`, " +
		"COALESCE(SUM(d.`return_amount`), 0) AS `return_amount`, " +
		"COALESCE(SUM(d.`sub_recharge_amount`), 0) AS `sub_recharge_amount`, " +
		"COALESCE(SUM(d.`invite_reward_amount`), 0) AS `reward_today` " +
		"FROM `" + statDailyTable + "` d " + statJoin + " WHERE " + where
	if err := s.db().WithContext(ctx).Raw(sumSQL, args...).Scan(&t).Error; err != nil {
		return nil, err
	}
	t.AnchorInflow = t.RechargeAmount + t.RechargeAdmin + t.WelfareGrant

	// 库存快照：末日行合计，末日存在未固化行则置 null
	var lastDay string
	if err := s.db().WithContext(ctx).Raw(
		"SELECT MAX(d.`stat_date`) FROM `"+statDailyTable+"` d "+statJoin+" WHERE "+where,
		args...).Scan(&lastDay).Error; err != nil {
		return nil, err
	}
	if lastDay != "" {
		var snap struct {
			InventoryEnd *float64 `gorm:"column:inventory_end"`
			Pending      int64    `gorm:"column:pending"`
		}
		snapSQL := "SELECT SUM(CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`inventory_end` END) AS `inventory_end`, " +
			"COUNT(CASE WHEN d.`finalized_at` IS NULL THEN 1 END) AS `pending` " +
			"FROM `" + statDailyTable + "` d " + statJoin + " WHERE " + where + " AND d.`stat_date` = ?"
		if err := s.db().WithContext(ctx).Raw(snapSQL, append(append([]any{}, args...), lastDay)...).Scan(&snap).Error; err != nil {
			return nil, err
		}
		if snap.Pending == 0 {
			t.InventoryEnd = round2p(snap.InventoryEnd)
		}
	}

	// 当日新增下级：区间逐日新增之和
	var subCount struct {
		C int64 `gorm:"column:c"`
	}
	if err := s.db().WithContext(ctx).Raw(
		"SELECT COUNT(*) AS c FROM `"+statDailyTable+"` WHERE `anchor_id` IN (SELECT DISTINCT d.`user_id` FROM `"+statDailyTable+"` d "+statJoin+" WHERE "+where+") AND `is_new` = 1 AND `stat_date` BETWEEN ? AND ?",
		append(append([]any{}, args...), f.from, f.to)...).Scan(&subCount).Error; err != nil {
		return nil, err
	}
	t.SubUserCount = subCount.C
	t.Nickname = "总计"
	return &t, nil
}

// subtreeJoinDates 展开主播下级树，返回直接 / 间接下级的 join 日期有序列表（visited 防环）
func subtreeJoinDates(children map[int64][]userMini, anchorID int64) (direct, indirect []string) {
	visited := map[int64]struct{}{anchorID: {}}
	level := children[anchorID]
	for _, u := range level {
		if _, ok := visited[u.ID]; ok {
			continue
		}
		visited[u.ID] = struct{}{}
		direct = append(direct, u.JoinTime.Format("2006-01-02"))
	}
	for len(level) > 0 {
		var next []userMini
		for _, u := range level {
			for _, c := range children[u.ID] {
				if _, ok := visited[c.ID]; ok {
					continue
				}
				visited[c.ID] = struct{}{}
				indirect = append(indirect, c.JoinTime.Format("2006-01-02"))
				next = append(next, c)
			}
		}
		level = next
	}
	sort.Strings(direct)
	sort.Strings(indirect)
	return direct, indirect
}

// countLTE / countEQ 有序日期列表中 <= date 与 == date 的个数
func countLTE(dates []string, date string) int {
	return sort.SearchStrings(dates, shiftDay(date))
}

func countEQ(dates []string, date string) int {
	lo := sort.SearchStrings(dates, date)
	hi := sort.SearchStrings(dates, shiftDay(date))
	return hi - lo
}

// dayAmt 主播日序列金额行（下级充值前缀和输入）
type dayAmt struct {
	UserID int64   `gorm:"column:user_id"`
	DT     string  `gorm:"column:dt"`
	S      float64 `gorm:"column:s"`
}

// prefixSum 按 user_id 组织的日序列（须按 dt 升序）计算截至每日的累计金额
func prefixSum(days []dayAmt) map[int64]map[string]float64 {
	out := make(map[int64]map[string]float64)
	acc := make(map[int64]float64)
	for _, d := range days {
		acc[d.UserID] += d.S
		if out[d.UserID] == nil {
			out[d.UserID] = map[string]float64{}
		}
		out[d.UserID][d.DT] = acc[d.UserID]
	}
	return out
}

func addFloatP(p *float64, v float64) *float64 {
	if p == nil {
		return &v
	}
	sum := *p + v
	return &sum
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// shiftDay 日期串（YYYY-MM-DD）+1 天，供二分上界使用
func shiftDay(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date + "~"
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02")
}

func formatDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04:05")
}
