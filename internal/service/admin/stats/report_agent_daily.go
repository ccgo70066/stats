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

	"gorm.io/gorm"
)

// AgentDailyRow 代理统计（推广后台）代理×日明细行，口径复刻主后台 statistics/stat/Agent：
// 今日充值=真实充值+后台充值+后台奖励发放，代理消费统计=开箱+对战+汰换+升级（直读 aa_stat_user_daily）；
// 下级人数/下级充值/分成一律从业务源现算，注册与充值发生即可见；库存为当日0点快照，未固化置 null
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
	SubUserCount   int64    `json:"sub_user_count" gorm:"-"`      // 今日新增下级用户：按下级注册日现算
	SubRecharge    float64  `json:"sub_recharge_amount" gorm:"-"` // 今日下级用户充值：按充值订单现算
	SubTotalCount  int64    `json:"sub_total_count" gorm:"-"`     // 下级用户总数：按下级注册日累计现算
	RewardToday    float64  `json:"reward_today" gorm:"-"`        // 今日分成：按代理分成流水现算
	SubRechargeCum float64  `json:"sub_recharge_cum" gorm:"-"`    // 下级用户总充值：按下级归属聚合成功订单至统计日
	SubAdminCum    float64  `json:"sub_admin_cum" gorm:"-"`       // 下级用户后台充值：按下级归属聚合后台充值订单至统计日
	RewardCum      float64  `json:"reward_cum" gorm:"-"`          // 总分成：按代理分成流水聚合至统计日
}

// agentDayCell 某代理某日的业务源增量（下级注册数、下级充值与后台充值、分成入账）
type agentDayCell struct {
	newSubs  int64
	recharge float64
	admin    float64
	reward   float64
}

// agentCum 某代理截至某统计日的累计取值（下级总数、下级充值、下级后台充值、分成）
type agentCum struct {
	subTotal    int64
	subRecharge float64
	subAdmin    float64
	reward      float64
}

// agentDayAgg 某代理某统计日的现算点：当日增量 + 截至当日累计（按日期升序，供二分回落到之前最近一日）
type agentDayAgg struct {
	date        string
	newSubs     int64
	subRecharge float64
	rewardToday float64
	cum         agentCum
}

// AgentDailyReportService 推广后台代理统计服务：明细驱动集取业务库代理宽表 + aa_user 有效代理，指标现算业务源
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

// db 业务库句柄：宽表聚合以原生 SQL 拼装，别名恒定（驱动集 k、代理宽表 d、aa_user u、用户日统计 s）
func (s *AgentDailyReportService) db() *gorm.DB {
	return s.repo.DB()
}

var (
	agentDailyTable = biz.StatAgentDaily{}.TableName()
	agentUserTable  = biz.User{}.TableName()
	agentOrderTable = biz.PayxOrder{}.TableName()
	// agentUserValid aa_user 有效用户条件（无别名场景，BotCond 依赖别名 u）
	agentUserValid = "IFNULL(`type`, 1) NOT IN (3, 4) AND `status` <> -1"
	// agentMemberCond 下级有效条件（别名 u，剔除机器人/已删除与代理自引用）
	agentMemberCond = "u.`id` <> u.`agent_id` AND IFNULL(u.`type`, 1) NOT IN (3, 4) AND u.`status` <> -1"
	// agentPayDay 充值归集日：后台补单可能不回写 paid_at，与 StatService 归集口径一致
	agentPayDay = "IFNULL(o.`paid_at`, o.`created_at`)"
)

// agentFrom 明细驱动集：宽表区间行并上「区间含今日时的全量有效代理当日行」，新建代理与下级无需等整点产数
// 返回 FROM 片段与置于 WHERE 参数之前的占位参数
func (f *ReportFilter) agentFrom() (string, []any) {
	keys := "(SELECT `agent_id`, `stat_date` FROM `" + agentDailyTable + "` WHERE `stat_date` BETWEEN ? AND ?"
	args := []any{f.from, f.to}
	if today := time.Now().Format("2006-01-02"); f.from <= today && today <= f.to {
		keys += " UNION SELECT `id`, ? FROM `" + agentUserTable + "` WHERE `is_agent` = 1 AND " + agentUserValid
		args = append(args, today)
	}
	keys += ") k"
	from := keys +
		" LEFT JOIN `" + agentDailyTable + "` d ON d.`agent_id` = k.`agent_id` AND d.`stat_date` = k.`stat_date`" +
		" LEFT JOIN `" + agentUserTable + "` u ON u.`id` = k.`agent_id`" +
		" LEFT JOIN `" + statDailyTable + "` s ON s.`user_id` = k.`agent_id` AND s.`stat_date` = k.`stat_date`"
	return from, args
}

// applyAgent 代理统计基础条件：日期区间、代理排除机器人、业务员编码（代理自身 aa_user.channel_code）、代理 ID 与昵称检索
// 与三报表 applyBase 的差异在归属列：代理按自身渠道编码归属，不按宽表列，也不附带无渠道兜底
func (f *ReportFilter) applyAgent(w *condWriter) {
	w.add("k.`stat_date` BETWEEN ? AND ?", f.from, f.to)
	w.add(repoStats.BotCond)
	if f.codes != nil {
		w.add("u.`channel_code` IN ?", f.codes)
	}
	if f.userID > 0 {
		w.add("k.`agent_id` = ?", f.userID)
	}
	if f.nickname != "" {
		w.add("u.`nickname` LIKE ?", "%"+escapeLike(f.nickname)+"%")
	}
}

// agentDailySelect 明细行 SELECT：本人列取 aa_stat_user_daily 当日行业务源，库存按固化状态下发；
// 下级与分成列由 srcBuckets 现算，不经 SQL 下发
func agentDailySelect() string {
	return "DATE_FORMAT(k.`stat_date`, '%Y-%m-%d') AS `date`, k.`agent_id` AS `user_id`, " +
		"IFNULL(u.`nickname`, '') AS `nickname`, " +
		"DATE_FORMAT(u.`join_time`, '%Y-%m-%d %H:%i:%s') AS `join_time`, " +
		"IFNULL(s.`recharge_amount`, 0) + IFNULL(s.`recharge_admin`, 0) + IFNULL(s.`welfare_admin_grant`, 0) AS `recharge_total`, " +
		"IFNULL(s.`box_amount`, 0) + IFNULL(s.`battle_amount`, 0) + IFNULL(s.`contract_amount`, 0) + IFNULL(s.`upgrade_amount`, 0) AS `consume_total`, " +
		"CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`inventory_end` END AS `inventory_end`, " +
		"IFNULL(s.`pickup_amount`, 0) AS `pickup_amount`, IFNULL(s.`return_amount`, 0) AS `return_amount`"
}

// agentOrderSQL 排序白名单：仅 SQL 侧可得的列参与排序，派生列按底层表达式排序；
// 下级与分成列为业务源现算值（无法进 SQL），与主后台一致不提供排序，非法字段回落默认序
func agentOrderSQL(sortField, sortOrder string) string {
	order := " DESC"
	if strings.EqualFold(sortOrder, "asc") {
		order = " ASC"
	}
	recharge := "IFNULL(s.`recharge_amount`, 0) + IFNULL(s.`recharge_admin`, 0) + IFNULL(s.`welfare_admin_grant`, 0)"
	tail := ", k.`stat_date` DESC, k.`agent_id` DESC"
	switch sortField {
	case "date":
		return "k.`stat_date`" + order + ", (" + recharge + ") DESC, k.`agent_id` DESC"
	case "user_id":
		return "k.`agent_id`" + order + ", k.`stat_date` DESC"
	case "recharge_total":
		return "(" + recharge + ")" + order + tail
	case "consume_total":
		return "(IFNULL(s.`box_amount`, 0) + IFNULL(s.`battle_amount`, 0) + IFNULL(s.`contract_amount`, 0) + IFNULL(s.`upgrade_amount`, 0))" + order + tail
	case "inventory_end":
		return "d.`inventory_end` IS NULL, d.`inventory_end`" + order + tail
	case "pickup_amount":
		return "IFNULL(s.`pickup_amount`, 0)" + order + tail
	case "return_amount":
		return "IFNULL(s.`return_amount`, 0)" + order + tail
	}
	return "k.`stat_date` DESC, (" + recharge + ") DESC, k.`agent_id` DESC"
}

// AgentList 代理×日明细行分页 + 区间总计（summary），与导出共用同一口径；limit=0 为导出不分页
func (s *AgentDailyReportService) AgentList(ctx context.Context, f *ReportFilter) ([]AgentDailyRow, int64, *AgentDailyRow, error) {
	from, fromArgs := f.agentFrom()
	base := &condWriter{}
	f.applyAgent(base)
	where := strings.Join(base.conds, " AND ")
	args := append(append([]any{}, fromArgs...), base.args...)

	var total int64
	if err := s.db().WithContext(ctx).Raw("SELECT COUNT(*) FROM "+from+" WHERE "+where, args...).Scan(&total).Error; err != nil {
		return nil, 0, nil, err
	}
	if total == 0 {
		return nil, 0, nil, nil
	}

	// 驱动集内出现过的代理集合：明细与总计共用一次业务源聚合
	var agentIDs []int64
	if err := s.db().WithContext(ctx).Raw("SELECT DISTINCT k.`agent_id` FROM "+from+" WHERE "+where, args...).Scan(&agentIDs).Error; err != nil {
		return nil, 0, nil, err
	}
	buckets, err := s.srcBuckets(ctx, agentIDs, f.to)
	if err != nil {
		return nil, 0, nil, err
	}

	sql := "SELECT " + agentDailySelect() + " FROM " + from + " WHERE " + where +
		" ORDER BY " + agentOrderSQL(f.sortField, f.sortOrder)
	listArgs := args
	if f.limit > 0 {
		sql += " LIMIT ? OFFSET ?"
		listArgs = append(append([]any{}, args...), f.limit, (f.page-1)*f.limit)
	}
	var rows []AgentDailyRow
	if err := s.db().WithContext(ctx).Raw(sql, listArgs...).Scan(&rows).Error; err != nil {
		return nil, 0, nil, err
	}
	for i := range rows {
		applyAgentSrc(&rows[i], agentSrcAt(buckets[rows[i].UserID], rows[i].Date))
		finalizeAgentRow(&rows[i])
	}

	summary, err := s.summary(ctx, f, from, where, args, agentIDs, buckets)
	if err != nil {
		return nil, 0, nil, err
	}
	return rows, total, summary, nil
}

// srcBuckets 各代理截至 to 的逐日现算点（按日期升序）：下级人数取 aa_user 注册日、下级充值取 aa_payx_order 成功单、
// 分成取代理分成流水；三者均按下级（或代理）当前归属聚合，不受代理宽表产数窗口影响
func (s *AgentDailyReportService) srcBuckets(ctx context.Context, ids []int64, to string) (map[int64][]agentDayAgg, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	cells := make(map[int64]map[string]*agentDayCell, len(ids))
	put := func(aid int64, date string, fn func(*agentDayCell)) {
		byDate := cells[aid]
		if byDate == nil {
			byDate = make(map[string]*agentDayCell)
			cells[aid] = byDate
		}
		c := byDate[date]
		if c == nil {
			c = &agentDayCell{}
			byDate[date] = c
		}
		fn(c)
	}

	var members []struct {
		AgentID int64  `gorm:"column:agent_id"`
		Date    string `gorm:"column:date"`
		Cnt     int64  `gorm:"column:cnt"`
	}
	if err := s.db().WithContext(ctx).Raw(
		"SELECT `agent_id`, DATE_FORMAT(`join_time`, '%Y-%m-%d') AS `date`, COUNT(*) AS `cnt` FROM `"+agentUserTable+"` "+
			"WHERE `agent_id` IN ? AND `id` <> `agent_id` AND "+agentUserValid+" AND `join_time` <= ? GROUP BY `agent_id`, `date`",
		ids, to+" 23:59:59").Scan(&members).Error; err != nil {
		return nil, err
	}
	for _, m := range members {
		aid, date, cnt := m.AgentID, m.Date, m.Cnt
		put(aid, date, func(c *agentDayCell) { c.newSubs += cnt })
	}

	var orders []struct {
		AgentID  int64   `gorm:"column:agent_id"`
		Date     string  `gorm:"column:date"`
		Recharge float64 `gorm:"column:recharge"`
		Admin    float64 `gorm:"column:admin"`
	}
	if err := s.db().WithContext(ctx).Raw(
		"SELECT u.`agent_id`, DATE_FORMAT("+agentPayDay+", '%Y-%m-%d') AS `date`, "+
			"SUM(o.`amount`) AS `recharge`, "+
			"SUM(CASE WHEN o.`is_reorder` = "+strconv.Itoa(biz.PayOrderReorderBackendRecharge)+" THEN o.`amount` ELSE 0 END) AS `admin` "+
			"FROM `"+agentOrderTable+"` o JOIN `"+agentUserTable+"` u ON u.`id` = o.`user_id` AND "+agentMemberCond+" "+
			"WHERE u.`agent_id` IN ? AND o.`status` = "+strconv.Itoa(biz.PayOrderStatusSuccess)+" AND "+agentPayDay+" <= ? "+
			"GROUP BY u.`agent_id`, `date`",
		ids, to+" 23:59:59").Scan(&orders).Error; err != nil {
		return nil, err
	}
	for _, r := range orders {
		aid, date, recharge, admin := r.AgentID, r.Date, r.Recharge, r.Admin
		put(aid, date, func(c *agentDayCell) { c.recharge += recharge; c.admin += admin })
	}

	var shares []struct {
		AgentID int64   `gorm:"column:agent_id"`
		Date    string  `gorm:"column:date"`
		Reward  float64 `gorm:"column:reward"`
	}
	if err := database.DB().WithContext(ctx).Raw(
		"SELECT pa.`user_id` AS `agent_id`, DATE_FORMAT(bl.`created_at`, '%Y-%m-%d') AS `date`, SUM(bl.`amount`) AS `reward` "+
			"FROM `"+model.PromotionAgentBalancelog{}.TableName()+"` bl "+
			"JOIN `"+model.PromotionAgent{}.TableName()+"` pa ON pa.`id` = bl.`agent_id` "+
			"WHERE pa.`user_id` IN ? AND bl.`memo` LIKE ? AND bl.`amount` > 0 AND bl.`created_at` <= ? "+
			"GROUP BY pa.`user_id`, `date`",
		ids, "代理充值%", to+" 23:59:59").Scan(&shares).Error; err != nil {
		return nil, err
	}
	for _, r := range shares {
		aid, date, reward := r.AgentID, r.Date, r.Reward
		put(aid, date, func(c *agentDayCell) { c.reward += reward })
	}

	buckets := make(map[int64][]agentDayAgg, len(cells))
	for aid, byDate := range cells {
		dates := make([]string, 0, len(byDate))
		for dt := range byDate {
			dates = append(dates, dt)
		}
		sort.Strings(dates)
		points := make([]agentDayAgg, 0, len(dates))
		var running agentCum
		for _, dt := range dates {
			c := byDate[dt]
			running.subTotal += c.newSubs
			running.subRecharge += c.recharge
			running.subAdmin += c.admin
			running.reward += c.reward
			points = append(points, agentDayAgg{
				date:        dt,
				newSubs:     c.newSubs,
				subRecharge: c.recharge,
				rewardToday: c.reward,
				cum:         running,
			})
		}
		buckets[aid] = points
	}
	return buckets, nil
}

// agentSrcAt 取某统计日的现算点：源侧该日无数据时当日增量置 0、累计回落到之前最近一日
func agentSrcAt(points []agentDayAgg, date string) agentDayAgg {
	i := sort.Search(len(points), func(i int) bool { return points[i].date >= date })
	if i < len(points) && points[i].date == date {
		return points[i]
	}
	if i == 0 {
		return agentDayAgg{}
	}
	return agentDayAgg{cum: points[i-1].cum}
}

// applyAgentSrc 把现算点写入明细行
func applyAgentSrc(r *AgentDailyRow, a agentDayAgg) {
	r.SubUserCount = a.newSubs
	r.SubRecharge = a.subRecharge
	r.SubTotalCount = a.cum.subTotal
	r.RewardToday = a.rewardToday
	r.SubRechargeCum = a.cum.subRecharge
	r.SubAdminCum = a.cum.subAdmin
	r.RewardCum = a.cum.reward
}

// summary 总计行：本人列取筛选区间求和，下级新增与下级充值取区间求和，累计与快照列取各代理截至区间末日的值（区间求和会把历史重复计入）
func (s *AgentDailyReportService) summary(ctx context.Context, f *ReportFilter, from, where string, args []any,
	agentIDs []int64, buckets map[int64][]agentDayAgg) (*AgentDailyRow, error) {
	var agg struct {
		RechargeTotal float64 `gorm:"column:recharge_total"`
		ConsumeTotal  float64 `gorm:"column:consume_total"`
		PickupAmount  float64 `gorm:"column:pickup_amount"`
		ReturnAmount  float64 `gorm:"column:return_amount"`
		LastDay       string  `gorm:"column:last_day"`
		Unfinalized   int64   `gorm:"column:unfinalized"`
	}
	sumSQL := "SELECT COALESCE(SUM(IFNULL(s.`recharge_amount`, 0) + IFNULL(s.`recharge_admin`, 0) + IFNULL(s.`welfare_admin_grant`, 0)), 0) AS `recharge_total`, " +
		"COALESCE(SUM(IFNULL(s.`box_amount`, 0) + IFNULL(s.`battle_amount`, 0) + IFNULL(s.`contract_amount`, 0) + IFNULL(s.`upgrade_amount`, 0)), 0) AS `consume_total`, " +
		"COALESCE(SUM(IFNULL(s.`pickup_amount`, 0)), 0) AS `pickup_amount`, " +
		"COALESCE(SUM(IFNULL(s.`return_amount`, 0)), 0) AS `return_amount`, " +
		"IFNULL(DATE_FORMAT(MAX(k.`stat_date`), '%Y-%m-%d'), '') AS `last_day`, " +
		"COALESCE(SUM(CASE WHEN d.`finalized_at` IS NULL THEN 1 ELSE 0 END), 0) AS `unfinalized` " +
		"FROM " + from + " WHERE " + where
	if err := s.db().WithContext(ctx).Raw(sumSQL, args...).Scan(&agg).Error; err != nil {
		return nil, err
	}
	t := AgentDailyRow{
		RechargeTotal: agg.RechargeTotal,
		ConsumeTotal:  agg.ConsumeTotal,
		PickupAmount:  agg.PickupAmount,
		ReturnAmount:  agg.ReturnAmount,
	}

	if len(agentIDs) > 0 {
		var newSubs int64
		if err := s.db().WithContext(ctx).Raw(
			"SELECT COUNT(*) FROM `"+agentUserTable+"` WHERE `agent_id` IN ? AND `id` <> `agent_id` AND "+agentUserValid+" AND `join_time` BETWEEN ? AND ?",
			agentIDs, f.from+" 00:00:00", f.to+" 23:59:59").Scan(&newSubs).Error; err != nil {
			return nil, err
		}
		var subRecharge float64
		if err := s.db().WithContext(ctx).Raw(
			"SELECT COALESCE(SUM(o.`amount`), 0) FROM `"+agentOrderTable+"` o "+
				"JOIN `"+agentUserTable+"` u ON u.`id` = o.`user_id` AND "+agentMemberCond+" "+
				"WHERE u.`agent_id` IN ? AND o.`status` = "+strconv.Itoa(biz.PayOrderStatusSuccess)+" AND "+agentPayDay+" BETWEEN ? AND ?",
			agentIDs, f.from+" 00:00:00", f.to+" 23:59:59").Scan(&subRecharge).Error; err != nil {
			return nil, err
		}
		t.SubUserCount = newSubs
		t.SubRecharge = subRecharge

		var snap struct {
			InventoryEnd *float64 `gorm:"column:inventory_end"`
		}
		if err := s.db().WithContext(ctx).Raw(
			"SELECT COALESCE(SUM(CASE WHEN d.`finalized_at` IS NOT NULL THEN d.`inventory_end` ELSE 0 END), 0) AS `inventory_end` "+
				"FROM `"+agentDailyTable+"` d JOIN (SELECT `agent_id`, MAX(`stat_date`) AS `stat_date` FROM `"+agentDailyTable+"` "+
				"WHERE `agent_id` IN ? AND `stat_date` <= ? GROUP BY `agent_id`) last ON last.`agent_id` = d.`agent_id` AND last.`stat_date` = d.`stat_date`",
			agentIDs, f.to).Scan(&snap).Error; err != nil {
			return nil, err
		}
		t.InventoryEnd = snap.InventoryEnd

		for _, aid := range agentIDs {
			c := agentSrcAt(buckets[aid], f.to).cum
			t.SubTotalCount += c.subTotal
			t.SubRechargeCum += c.subRecharge
			t.SubAdminCum += c.subAdmin
			t.RewardCum += c.reward
		}
	}

	// 区间末日存在未固化（含尚未产行）的代理时库存整体不展示
	if agg.Unfinalized > 0 || agg.LastDay == "" {
		t.InventoryEnd = nil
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
