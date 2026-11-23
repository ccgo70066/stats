package stats

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 重构批量参数：订单重放按游标分批读取，账户写回按批更新，避免逐笔往返
const (
	replayBatchSize = 2000 // 逐笔重放时单次读取的成功订单数
	rebuildBatchRow = 200  // 代理账户批量写回的单批行数
)

// accountColumns 重构可覆盖写回的代理累计列
var accountColumns = []string{"total_recharge", "score", "total_amount", "balance", "level", "total_count"}

// channelColumns 重构可覆盖写回的业务员累计列：只重建累计充值与累计人数，
// score / level / balance / total_amount 等分成相关列仍由充值结算队列维护，重构不触碰
var channelColumns = []string{"total_recharge", "total_count"}

// Rebuild 统计全量重构：以业务库源数据为准，重建代理累计与三张统计表
//
// 与逐日定时统计的差别只在数据来源与区间：定时统计按消息增量累加、且只跑昨日，
// 重构一次性回溯历史，用于口径修正或消息漏投后把账拉平。覆盖范围：
//   - 代理累计四列（累计充值 / 累计人数 / 总分成 / 分成余额）：按业务库成功订单逐笔重放；
//   - 业务员累计两列（累计充值 / 累计人数）：按当前业务员编码归因全量成功订单与在册用户重算；
//   - 推广统计 stats_promotion：按区间逐日整批重建；
//   - 代理统计 stats_agent：同上，分成列取重算后的代理累计快照；
//   - 运营统计 stats_operation：只覆盖可溯源的新增人数与充值金额，新增付费 / 裂变 / 活跃保留原值
//
// 已知口径边界（重构本身无法回溯的信息）：
//   - 分成比例与在册人数是当前快照，历史某天用过的比例与当时在册人数无法还原；
//   - 分成余额等于重放得到的收益总额，不扣减已发生的提现；
//   - 人工调整过的经验与收益（SetScore 等）会被重放结果覆盖
type Rebuild struct {
	dailyPromotion *DailyPromotion
	dailyAgent     *DailyAgent
	operRepo       *repoStats.StatsOperationRepository
	userRepo       *repoUser.UserRepository
	rechargeRepo   *repoUser.RechargeRepository
}

// NewRebuild 创建统计全量重构实例
// 仓储由调用方注入以保持分层依赖方向，业务库仓储取自 database.extra 中的实例
func NewRebuild(
	promoRepo *repoStats.StatsPromotionRepository,
	agentRepo *repoStats.StatsAgentRepository,
	operRepo *repoStats.StatsOperationRepository,
	userRepo *repoUser.UserRepository,
	rechargeRepo *repoUser.RechargeRepository,
) *Rebuild {
	return &Rebuild{
		dailyPromotion: NewDailyPromotion(promoRepo, userRepo, rechargeRepo),
		dailyAgent:     NewDailyAgent(agentRepo, userRepo, rechargeRepo),
		operRepo:       operRepo,
		userRepo:       userRepo,
		rechargeRepo:   rechargeRepo,
	}
}

// AgentAccount 代理累计中可由重构重算的一组值
type AgentAccount struct {
	TotalRecharge float64 // 累计充值：名下成功订单金额合计
	TotalCount    int64   // 累计人数：名下在册用户数
	TotalAmount   float64 // 总分成：逐笔收益合计
	Balance       float64 // 分成余额：等于总分成（不扣提现）
	Score         float64 // 经验：与累计充值同源
	Level         int64   // 等级：按累加后的经验对照启用等级门槛重算
}

// AgentAccountDiff 单个代理重算前后的对比
type AgentAccountDiff struct {
	AgentID int64
	Code    string
	Before  AgentAccount
	After   AgentAccount
}

// ChannelAccount 业务员累计中可由重构重算的一组值
type ChannelAccount struct {
	TotalRecharge float64 // 累计充值：名下成功订单金额合计（按下单用户当前业务员编码归因）
	TotalCount    int64   // 累计人数：名下在册用户数
}

// ChannelAccountDiff 单个业务员重算前后的对比
type ChannelAccountDiff struct {
	ChannelID int64
	Code      string
	Before    ChannelAccount
	After     ChannelAccount
}

// RebuildResult 一次重构的产出摘要
type RebuildResult struct {
	From            time.Time // 起始统计日
	To              time.Time // 结束统计日
	Days            int       // 实际重构的天数
	Accounts        []AgentAccountDiff
	ChannelAccounts []ChannelAccountDiff // 已写回的业务员累计差异
	OrphanOrders    int64                // 归属到主库已不存在的代理、重放时被跳过的订单笔数
	OrphanAgentID   []int64              // 上述订单涉及的代理 ID，升序去重
	PromotionRows   int                  // 重建的推广统计行数
	AgentRows       int                  // 重建的代理统计行数
	OperationRows   int                  // 覆盖的运营统计行数
}

// Run 重构 [from, to] 闭区间内每个统计日的各项数据，并全量重算代理累计
// from 与 to 自动归一到当日零点；代理累计按业务库全部历史订单重放，不受区间限制
func (r *Rebuild) Run(ctx context.Context, from, to time.Time) (*RebuildResult, error) {
	from, to = dayStart(from), dayStart(to)
	if from.After(to) {
		return nil, fmt.Errorf("start date %s is after end date %s", from.Format(time.DateOnly), to.Format(time.DateOnly))
	}

	rules, err := loadLevelRules(ctx)
	if err != nil {
		return nil, err
	}
	agentUsers, err := r.userRepo.CountUsersByAgent(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("count active agent users: %w", err)
	}
	diffs, orphans, err := r.rebuildAgentAccounts(ctx, rules, agentUsers)
	if err != nil {
		return nil, err
	}

	// 实体在累计写回之后重新读取，统计行的分成列自然取到重算后的快照
	channels, err := gorm.G[model.PromotionChannel](database.DB().WithContext(ctx)).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query promoter: %w", err)
	}
	agents, err := gorm.G[model.PromotionAgent](database.DB().WithContext(ctx)).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query agent: %w", err)
	}

	// 日桶一次取回整段区间：窗口最远要覆盖到起始日所在月的上月整月，右端到结束日次日
	src, err := r.loadSources(ctx, newDayWindowFromDay(from).lastMonth, to.AddDate(0, 0, 1), agentUsers)
	if err != nil {
		return nil, err
	}

	result := &RebuildResult{
		From:          from,
		To:            to,
		Accounts:      diffs,
		OrphanOrders:  orphans.count,
		OrphanAgentID: orphans.agentIDs,
	}
	// 业务员累计与代理同口径不受区间限制：在册人数直接复用刚加载的业务库快照
	channelDiffs, err := r.rebuildChannelAccounts(ctx, channels, src.channelUsers)
	if err != nil {
		return nil, err
	}
	result.ChannelAccounts = channelDiffs
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		w := newDayWindowFromDay(day)
		if err := r.rebuildDay(ctx, w, channels, agents, rules.rates(), src); err != nil {
			return nil, fmt.Errorf("rebuild %s stats: %w", day.Format(time.DateOnly), err)
		}
		result.Days++
	}
	result.PromotionRows = result.Days * len(channels)
	result.AgentRows = result.Days * len(agents)
	result.OperationRows = result.Days * len(channels)
	return result, nil
}

// EarliestDataDate 业务库可用于重构的最早统计日：用户注册与成功订单创建中更早的一天
// 两处都无数据时返回零值时间，由调用方判断「业务库无可重构数据」
func (r *Rebuild) EarliestDataDate(ctx context.Context) (time.Time, error) {
	userAt, err := r.userRepo.MinUserJoinTime(ctx)
	if err != nil {
		return time.Time{}, fmt.Errorf("query earliest registration time: %w", err)
	}
	orderAt, err := r.rechargeRepo.MinOrderCreatedAt(ctx)
	if err != nil {
		return time.Time{}, fmt.Errorf("query earliest order time: %w", err)
	}

	earliest := userAt
	if earliest.IsZero() || (!orderAt.IsZero() && orderAt.Before(earliest)) {
		earliest = orderAt
	}
	if earliest.IsZero() {
		return time.Time{}, nil
	}
	return dayStart(earliest), nil
}

// rebuildDay 重构单个统计日：推广统计与代理统计整批重建，运营统计只覆盖可溯源列
func (r *Rebuild) rebuildDay(ctx context.Context, w dayWindow, channels []model.PromotionChannel, agents []model.PromotionAgent, rates map[int64]float64, src *rebuildSources) error {
	if err := r.dailyPromotion.collectWith(ctx, w, channels, rates, src.promotionTeam(w)); err != nil {
		return fmt.Errorf("rebuild promotion stats: %w", err)
	}
	if err := r.dailyAgent.collectWith(ctx, w, agents, rates, src.agentTeam(w)); err != nil {
		return fmt.Errorf("rebuild agent stats: %w", err)
	}

	metrics := make(map[int64]repoStats.OperationDailyMetrics, len(channels))
	for _, ch := range channels {
		b := src.channels[trimmedCode(ch.Code)]
		metrics[int64(ch.ID)] = repoStats.OperationDailyMetrics{
			Count:  int(b.count(w.day, w.next)),
			Amount: b.amount(w.day, w.next),
		}
	}
	if err := r.operRepo.UpsertDailyMetrics(ctx, w.day, metrics); err != nil {
		return fmt.Errorf("rebuild operation stats: %w", err)
	}
	return nil
}

// agentReplay 单个代理的重放状态：after 从 0 起算，before 保留库内原值以便输出对比
type agentReplay struct {
	code   string
	before AgentAccount
	after  AgentAccount
}

// orphanReplay 重放期间命不中主库代理记录的订单归属情况
type orphanReplay struct {
	count    int64   // 被跳过的订单笔数
	agentIDs []int64 // 涉及的代理 ID，升序去重
}

// rebuildAgentAccounts 按业务库成功订单的时间顺序重放代理累计并批量写回
// 分成余额按选定口径等于收益总额（不扣提现），累计人数取业务库在册快照；
// 重算结果与库内一致的代理不写回，也不进入对比输出
func (r *Rebuild) rebuildAgentAccounts(ctx context.Context, rules levelRules, agentUsers map[int64]int64) ([]AgentAccountDiff, orphanReplay, error) {
	agents, err := gorm.G[model.PromotionAgent](database.DB().WithContext(ctx)).Find(ctx)
	if err != nil {
		return nil, orphanReplay{}, fmt.Errorf("query agent: %w", err)
	}

	states := make(map[int64]*agentReplay, len(agents))
	for _, ag := range agents {
		states[int64(ag.ID)] = &agentReplay{
			code:   ag.Code,
			before: agentAccountOf(ag),
			// 经验从 0 起算，起点等级即门槛 0 命中的等级（与建档默认等级一致）
			after: AgentAccount{Level: rules.reach(0)},
		}
	}

	orphans, err := r.replayOrders(ctx, states, rules)
	if err != nil {
		return nil, orphans, err
	}

	diffs := make([]AgentAccountDiff, 0, len(states))
	rows := make([]model.PromotionAgent, 0, len(states))
	for id, st := range states {
		after := st.after
		after.Balance = after.TotalAmount
		after.TotalCount = agentUsers[id]
		if after == st.before {
			continue
		}
		diffs = append(diffs, AgentAccountDiff{AgentID: id, Code: st.code, Before: st.before, After: after})
		rows = append(rows, accountRow(id, after))
	}
	slices.SortFunc(diffs, func(a, b AgentAccountDiff) int { return cmp.Compare(a.AgentID, b.AgentID) })

	if err := r.persistAgentAccounts(ctx, rows); err != nil {
		return nil, orphans, err
	}
	return diffs, orphans, nil
}

// replayOrders 按「创建时间 + 主键」游标分批读取成功订单并逐笔累加到对应代理
// 命不中主库代理的订单只计数不报错：代理删除后其历史流水仍在业务库，重构不应因此中断
func (r *Rebuild) replayOrders(ctx context.Context, states map[int64]*agentReplay, rules levelRules) (orphanReplay, error) {
	var (
		orphans orphanReplay
		after   *repoUser.RechargeOrder
	)
	seen := make(map[int64]struct{})

	for {
		orders, err := r.rechargeRepo.ScanSuccessOrdersAfter(ctx, after, replayBatchSize)
		if err != nil {
			return orphanReplay{}, fmt.Errorf("read successful orders: %w", err)
		}
		if len(orders) == 0 {
			break
		}

		for _, order := range orders {
			st, ok := states[order.AgentID]
			if !ok {
				orphans.count++
				seen[order.AgentID] = struct{}{}
				continue
			}
			// 本笔收益按充值前等级比例，等级按累加后的经验重算，与充值结算同口径
			income := roundMoney(order.Amount * rules.rateOf(st.after.Level) / 100)
			st.after.TotalRecharge += order.Amount
			st.after.Score += order.Amount
			st.after.TotalAmount += income
			st.after.Level = rules.reach(st.after.Score)
		}

		after = &orders[len(orders)-1]
		if len(orders) < replayBatchSize {
			break
		}
	}

	orphans.agentIDs = make([]int64, 0, len(seen))
	for id := range seen {
		orphans.agentIDs = append(orphans.agentIDs, id)
	}
	slices.Sort(orphans.agentIDs)
	return orphans, nil
}

// agentAccountOf 取库内的代理累计现值，作为重算前的对照
func agentAccountOf(ag model.PromotionAgent) AgentAccount {
	return AgentAccount{
		TotalRecharge: util.FromPtr(ag.TotalRecharge),
		TotalCount:    int64(util.FromPtr(ag.TotalCount)),
		TotalAmount:   ag.TotalAmount,
		Balance:       ag.Balance,
		Score:         util.FromPtr(ag.Score),
		Level:         int64(util.FromPtr(ag.Level)),
	}
}

// accountRow 组装只含累计列的代理记录，主键用于冲突更新定位既有行
func accountRow(id int64, acc AgentAccount) model.PromotionAgent {
	level := int(acc.Level)
	count := int(acc.TotalCount)
	return model.PromotionAgent{
		ID:            uint(id),
		TotalRecharge: util.Ptr(acc.TotalRecharge),
		Score:         util.Ptr(acc.Score),
		TotalAmount:   acc.TotalAmount,
		Balance:       acc.Balance,
		Level:         &level,
		TotalCount:    &count,
	}
}

// persistAgentAccounts 按主键批量覆盖写回代理累计列
// 用冲突更新代替逐条更新：Select 限定只写 id 与累计列，不触碰编码、绑定用户等既有字段
func (r *Rebuild) persistAgentAccounts(ctx context.Context, rows []model.PromotionAgent) error {
	if len(rows) == 0 {
		return nil
	}
	return database.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Select(append([]string{"id"}, accountColumns...)).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns(accountColumns),
			}).
			CreateInBatches(&rows, rebuildBatchRow).Error
	})
}

// rebuildChannelAccounts 重算并覆盖写回业务员表的累计充值与累计人数，返回已写回的差异列表
// 累计充值按当前归因口径全量重放（下单用户现所属业务员，与代理重放「改绑用户重新归属」同语义），
// 累计人数取业务库在册快照；重算结果与库内一致的业务员不写回，也不进入对比输出
func (r *Rebuild) rebuildChannelAccounts(ctx context.Context, channels []model.PromotionChannel, counts map[string]int64) ([]ChannelAccountDiff, error) {
	amounts, err := r.rechargeRepo.SumRechargeByChannel(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("count promoter total recharges: %w", err)
	}

	diffs := make([]ChannelAccountDiff, 0, len(channels))
	rows := make([]model.PromotionChannel, 0, len(channels))
	for _, ch := range channels {
		code := trimmedCode(ch.Code)
		before := ChannelAccount{TotalRecharge: util.FromPtr(ch.TotalRecharge), TotalCount: int64(util.FromPtr(ch.TotalCount))}
		after := ChannelAccount{TotalRecharge: amounts[code], TotalCount: counts[code]}
		if after == before {
			continue
		}
		totalCount := int(after.TotalCount)
		// 以整行实体副本替换累计列后参与冲突更新：保留行内 weigh 等非空字段，
		// 使 AfterCreate 钩子命中「已指定权重」分支早退，不会顺手覆写 weigh 列
		row := ch
		row.TotalRecharge = util.Ptr(after.TotalRecharge)
		row.TotalCount = &totalCount
		rows = append(rows, row)
		diffs = append(diffs, ChannelAccountDiff{ChannelID: int64(ch.ID), Code: code, Before: before, After: after})
	}
	slices.SortFunc(diffs, func(a, b ChannelAccountDiff) int { return cmp.Compare(a.ChannelID, b.ChannelID) })

	if err := r.persistChannelAccounts(ctx, rows); err != nil {
		return nil, err
	}
	return diffs, nil
}

// persistChannelAccounts 按主键批量覆盖写回业务员累计列，口径同 persistAgentAccounts
func (r *Rebuild) persistChannelAccounts(ctx context.Context, rows []model.PromotionChannel) error {
	if len(rows) == 0 {
		return nil
	}
	return database.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Select(append([]string{"id"}, channelColumns...)).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns(channelColumns),
			}).
			CreateInBatches(&rows, rebuildBatchRow).Error
	})
}

// rebuildSources 重构期间反复取用的业务库聚合数据
// 逐日桶一次取回整段区间，再在内存里按窗口取和：业务库的 join_time / created_at 无索引，
// 逐日重复聚合会在重构长区间时把订单表反复全表扫描
type rebuildSources struct {
	channels     map[string]*dayBuckets // 按业务员编码的逐日新增人数与充值金额
	agents       map[int64]*dayBuckets  // 按代理 ID 的逐日新增人数与充值金额
	channelUsers map[string]int64       // 业务员在册人数快照
	agentUsers   map[int64]int64        // 代理在册人数快照
}

// loadSources 一次性取回 [from, to) 区间的逐日聚合与在册人数快照
func (r *Rebuild) loadSources(ctx context.Context, from, to time.Time, agentUsers map[int64]int64) (*rebuildSources, error) {
	channelUserRows, err := r.userRepo.AggregateUsersByChannelDays(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("count daily new promoter users: %w", err)
	}
	channelAmountRows, err := r.rechargeRepo.AggregateRechargeByChannelDays(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("count daily promoter team recharges: %w", err)
	}
	agentUserRows, err := r.userRepo.AggregateUsersByAgentDays(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("count daily new agent users: %w", err)
	}
	agentAmountRows, err := r.rechargeRepo.AggregateRechargeByAgentDays(ctx, from, to)
	if err != nil {
		return nil, fmt.Errorf("count daily agent team recharges: %w", err)
	}
	channelUsers, err := r.userRepo.CountUsersByChannel(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("count active promoter users: %w", err)
	}

	src := &rebuildSources{
		channels:     make(map[string]*dayBuckets),
		agents:       make(map[int64]*dayBuckets),
		channelUsers: channelUsers,
		agentUsers:   agentUsers,
	}
	for _, row := range channelUserRows {
		bucketOf(src.channels, row.Key).counts[row.Day] += row.Count
	}
	for _, row := range channelAmountRows {
		bucketOf(src.channels, row.Key).amounts[row.Day] += row.Amount
	}
	for _, row := range agentUserRows {
		bucketOf(src.agents, row.AgentID).counts[row.Day] += row.Count
	}
	for _, row := range agentAmountRows {
		bucketOf(src.agents, row.AgentID).amounts[row.Day] += row.Amount
	}
	return src, nil
}

// promotionTeam 组装给定统计日各业务员的团队数据，口径与逐日定时统计一致
func (s *rebuildSources) promotionTeam(w dayWindow) map[string]teamData {
	result := make(map[string]teamData, len(s.channels)+len(s.channelUsers))
	for code, total := range s.channelUsers {
		result[code] = teamDataOf(s.channels[code], w, total)
	}
	// 名下无在册用户但有历史流水的编码同样补齐，人数按零值
	for code := range s.channels {
		if _, ok := result[code]; !ok {
			result[code] = teamDataOf(s.channels[code], w, 0)
		}
	}
	return result
}

// agentTeam 组装给定统计日各代理的团队数据
func (s *rebuildSources) agentTeam(w dayWindow) map[int64]teamData {
	result := make(map[int64]teamData, len(s.agents)+len(s.agentUsers))
	for id, total := range s.agentUsers {
		result[id] = teamDataOf(s.agents[id], w, total)
	}
	for id := range s.agents {
		if _, ok := result[id]; !ok {
			result[id] = teamDataOf(s.agents[id], w, 0)
		}
	}
	return result
}

// dayBuckets 归属对象在各统计日的聚合值，缺日按零值处理
type dayBuckets struct {
	counts  map[time.Time]int64
	amounts map[time.Time]float64
}

// count 汇总 [from, to) 内的计数值，nil 接收者按零值返回
func (b *dayBuckets) count(from, to time.Time) int64 {
	if b == nil {
		return 0
	}
	var sum int64
	for day, v := range b.counts {
		if !day.Before(from) && day.Before(to) {
			sum += v
		}
	}
	return sum
}

// amount 汇总 [from, to) 内的金额，nil 接收者按零值返回
func (b *dayBuckets) amount(from, to time.Time) float64 {
	if b == nil {
		return 0
	}
	var sum float64
	for day, v := range b.amounts {
		if !day.Before(from) && day.Before(to) {
			sum += v
		}
	}
	return sum
}

// bucketOf 取或建归属键对应的日桶
func bucketOf[K comparable](set map[K]*dayBuckets, key K) *dayBuckets {
	if b, ok := set[key]; ok {
		return b
	}
	b := &dayBuckets{counts: make(map[time.Time]int64), amounts: make(map[time.Time]float64)}
	set[key] = b
	return b
}

// teamDataOf 由日桶与统计窗口组装归属对象在该统计日的团队数据
// 窗口含义与逐日定时统计一致：今日 = 统计日当天，本月 = 统计日所在月截至统计日结束
func teamDataOf(b *dayBuckets, w dayWindow, total int64) teamData {
	return teamData{
		total:             total,
		today:             b.count(w.day, w.next),
		yesterday:         b.count(w.prev, w.day),
		month:             b.count(w.month, w.next),
		lastMonth:         b.count(w.lastMonth, w.month),
		rechargeToday:     b.amount(w.day, w.next),
		rechargeYesterday: b.amount(w.prev, w.day),
	}
}

// levelRule 启用等级的充值门槛与赠送比例
type levelRule struct {
	level    int64
	score    float64
	giveRate float64
}

// levelRules 按充值门槛升序排列的启用等级规则，供重放在内存中取档，避免逐笔回查等级表
type levelRules []levelRule

// loadLevelRules 读取启用（status=true）的等级配置并按门槛升序返回
// 与充值结算 giveRateOfLevel / reachLevel 同源：禁用等级不参与取档与定级
func loadLevelRules(ctx context.Context) (levelRules, error) {
	levels, err := gorm.G[model.PromotionLevel](database.DB().WithContext(ctx)).
		Where("status = ?", true).
		Order("score ASC, level ASC").
		Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query level config: %w", err)
	}

	rules := make(levelRules, 0, len(levels))
	for _, lv := range levels {
		rules = append(rules, levelRule{level: lv.Level, score: lv.Score, giveRate: lv.GiveRate})
	}
	return rules, nil
}

// rateOf 取指定等级的赠送比例（百分数），等级未配置或已禁用时按 0 处理
func (rs levelRules) rateOf(level int64) float64 {
	for _, r := range rs {
		if r.level == level {
			return r.giveRate
		}
	}
	return 0
}

// reach 取门槛不超过经验的最高等级，无任何门槛满足时归 0
// 规则已按门槛升序，从后往前取首个命中即为最高档
func (rs levelRules) reach(score float64) int64 {
	for i := len(rs) - 1; i >= 0; i-- {
		if rs[i].score <= score {
			return rs[i].level
		}
	}
	return 0
}

// rates 转出「等级 → 赠送比例」映射，供统计行按等级取分成比例
func (rs levelRules) rates() map[int64]float64 {
	result := make(map[int64]float64, len(rs))
	for _, r := range rs {
		result[r.level] = r.giveRate
	}
	return result
}

// trimmedCode 归一化主库业务员编码，与统计行组装时的取值口径一致
func trimmedCode(code *string) string {
	return strings.TrimSpace(util.FromPtr(code))
}

// roundMoney 金额按两位小数四舍五入，与收益 / 余额列的 decimal(10,2) 精度对齐
// 充值结算同包外不可复用，此处保持与其一致的独立实现
func roundMoney(v float64) float64 {
	return math.Round(v*100) / 100
}
