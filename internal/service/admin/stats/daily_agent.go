package stats

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
)

// DailyAgent 每日代理统计：把各代理的分成与团队数据汇总成一行写入代理统计表
// 与 DailyPromotion 同构，区别只在归属键：代理以 aa_user.agent_id 直接归属，不经业务员编码；
// 分成比例与总分成 / 剩余分成同样取代理累计的每日快照，代理后续变化不回填历史天
type DailyAgent struct {
	repo         *repoStats.StatsAgentRepository
	userRepo     *repoUser.UserRepository
	rechargeRepo *repoUser.RechargeRepository
}

// NewDailyAgent 创建每日代理统计实例
// 业务库仓储按 database.extra 中的实例装配，由调用方注入以保持分层依赖方向
func NewDailyAgent(repo *repoStats.StatsAgentRepository, userRepo *repoUser.UserRepository, rechargeRepo *repoUser.RechargeRepository) *DailyAgent {
	return &DailyAgent{repo: repo, userRepo: userRepo, rechargeRepo: rechargeRepo}
}

// Run 以当前时间为基准执行一次统计，供定时任务直接挂载
func (d *DailyAgent) Run(ctx context.Context) error {
	return d.Collect(ctx, time.Now())
}

// Collect 以运行时间为基准统计前一日（统计日）并落库，供定时任务直接挂载
func (d *DailyAgent) Collect(ctx context.Context, now time.Time) error {
	return d.collectWindow(ctx, newDayWindow(now))
}

// CollectDate 重跑指定统计日的代理统计，供补算历史天调用
// day 为统计日（自动归一到当日零点）；落库幂等，先清理该日给定代理旧行再整批写入
func (d *DailyAgent) CollectDate(ctx context.Context, day time.Time) error {
	return d.collectWindow(ctx, newDayWindowFromDay(dayStart(day)))
}

// InitAgent 新注册代理的统计日建行：只为该代理汇总并覆盖统计日的一行，不动同日其他代理的实时累加结果
// 供推广后台添加代理后立即补出代理统计行；次日定时任务按同一口径整日重建该行，重跑结果一致
func (d *DailyAgent) InitAgent(ctx context.Context, ag model.PromotionAgent, day time.Time) error {
	w := newDayWindowFromDay(dayStart(day))
	rates, err := giveRateByLevel(ctx)
	if err != nil {
		return err
	}
	team, err := d.agentTeamData(ctx, w, int64(ag.ID))
	if err != nil {
		return err
	}
	agentID := int64(ag.ID)
	return d.repo.ReplaceDaily(ctx, w.day, []int64{agentID}, []model.StatsAgent{buildAgentRow(ag, w, rates, map[int64]teamData{agentID: team})})
}

// collectWindow 按给定统计窗口汇总各代理的分成与团队数据并落库
// 先取主库代理与等级比例，再按窗口从业务库聚合归属数据，最后交给 collectWith 落库
func (d *DailyAgent) collectWindow(ctx context.Context, w dayWindow) error {
	agents, err := gorm.G[model.PromotionAgent](database.DB().WithContext(ctx)).Find(ctx)
	if err != nil {
		return fmt.Errorf("query agent: %w", err)
	}
	if len(agents) == 0 {
		return nil
	}

	rates, err := giveRateByLevel(ctx)
	if err != nil {
		return err
	}
	team, err := d.loadAgentData(ctx, w)
	if err != nil {
		return err
	}
	return d.collectWith(ctx, w, agents, rates, team)
}

// collectWith 用给定的代理与团队聚合结果落库统计日行
// 与 collectWindow 拆分为两层，使逐日统计与一次取回整段区间的统计重构共用同一套行组装与写入口径
func (d *DailyAgent) collectWith(ctx context.Context, w dayWindow, agents []model.PromotionAgent, rates map[int64]float64, team map[int64]teamData) error {
	rows := make([]model.StatsAgent, 0, len(agents))
	agentIDs := make([]int64, 0, len(agents))
	for _, ag := range agents {
		agentIDs = append(agentIDs, int64(ag.ID))
		rows = append(rows, buildAgentRow(ag, w, rates, team))
	}

	// 先清理统计日已有的行再整批写入，保证重跑结果一致
	return d.repo.ReplaceDaily(ctx, w.day, agentIDs, rows)
}

// buildAgentRow 汇总单个代理的统计行
// 团队数据按代理 ID 匹配，业务库无对应数据时各项取零值；分成比例按代理当前等级取启用等级的赠送比例
func buildAgentRow(ag model.PromotionAgent, w dayWindow, rates map[int64]float64, team map[int64]teamData) model.StatsAgent {
	data := team[int64(ag.ID)]

	return model.StatsAgent{
		AgentID:           util.Ptr(int64(ag.ID)),
		Date:              util.Ptr(w.day),
		ShareRate:         util.Ptr(rates[int64(util.FromPtr(ag.Level))]),
		TotalAmount:       util.Ptr(ag.TotalAmount),
		Amount:            util.Ptr(ag.Balance),
		TodayRecharge:     util.Ptr(data.rechargeToday),
		YesterdayRecharge: util.Ptr(data.rechargeYesterday),
		Count:             util.Ptr(data.total),
		TodayCount:        util.Ptr(int(data.today)),
		YesterdayCount:    util.Ptr(int(data.yesterday)),
		MonthCount:        util.Ptr(int(data.month)),
		LastMonthCount:    util.Ptr(int(data.lastMonth)),
	}
}

// agentTeamData 按单个代理聚合业务库的用户与充值数据
// 与 loadAgentData 共用窗口顺序与口径，逐窗口按代理过滤，使新增代理时无需全站分组
func (d *DailyAgent) agentTeamData(ctx context.Context, w dayWindow, agentID int64) (teamData, error) {
	total, err := d.userRepo.CountUsersOfAgent(ctx, agentID, nil)
	if err != nil {
		return teamData{}, fmt.Errorf("count agent %d users: %w", agentID, err)
	}

	userPeriods := w.userPeriods()
	newUsers := make([]int64, 0, len(userPeriods))
	for i := range userPeriods {
		cnt, err := d.userRepo.CountUsersOfAgent(ctx, agentID, &userPeriods[i])
		if err != nil {
			return teamData{}, fmt.Errorf("count new agent %d users: %w", agentID, err)
		}
		newUsers = append(newUsers, cnt)
	}

	rechargePeriods := w.rechargePeriods()
	recharges := make([]float64, 0, len(rechargePeriods))
	for i := range rechargePeriods {
		amount, err := d.rechargeRepo.SumRechargeOfAgent(ctx, agentID, rechargePeriods[i])
		if err != nil {
			return teamData{}, fmt.Errorf("sum agent %d team recharges: %w", agentID, err)
		}
		recharges = append(recharges, amount)
	}

	return teamData{
		total:             total,
		today:             newUsers[idxToday],
		yesterday:         newUsers[idxYesterday],
		month:             newUsers[idxMonth],
		lastMonth:         newUsers[idxLastMonth],
		rechargeToday:     recharges[idxToday],
		rechargeYesterday: recharges[idxYesterday],
	}, nil
}

// loadAgentData 按代理 ID 聚合业务库的用户与充值数据
// 仓储已剔除未绑定代理（agent_id 为 0 或 NULL）的用户与订单，避免无归属数据被误计入代理
func (d *DailyAgent) loadAgentData(ctx context.Context, w dayWindow) (map[int64]teamData, error) {
	totals, err := d.userRepo.CountUsersByAgent(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("count active agent users: %w", err)
	}

	userPeriods := w.userPeriods()
	newUsers := make([]map[int64]int64, 0, len(userPeriods))
	for i := range userPeriods {
		counts, err := d.userRepo.CountUsersByAgent(ctx, &userPeriods[i])
		if err != nil {
			return nil, fmt.Errorf("count new agent users: %w", err)
		}
		newUsers = append(newUsers, counts)
	}

	rechargePeriods := w.rechargePeriods()
	recharges := make([]map[int64]float64, 0, len(rechargePeriods))
	for i := range rechargePeriods {
		amounts, err := d.rechargeRepo.SumRechargeByAgent(ctx, rechargePeriods[i])
		if err != nil {
			return nil, fmt.Errorf("count agent team recharges: %w", err)
		}
		recharges = append(recharges, amounts)
	}

	// 代理 ID 取各窗口聚合结果的并集，某代理在某个窗口内无数据时按零值补齐
	ids := make(map[int64]struct{}, len(totals))
	for id := range totals {
		ids[id] = struct{}{}
	}
	for _, counts := range newUsers {
		for id := range counts {
			ids[id] = struct{}{}
		}
	}
	for _, amounts := range recharges {
		for id := range amounts {
			ids[id] = struct{}{}
		}
	}

	result := make(map[int64]teamData, len(ids))
	for id := range ids {
		result[id] = teamData{
			total:             totals[id],
			today:             newUsers[idxToday][id],
			yesterday:         newUsers[idxYesterday][id],
			month:             newUsers[idxMonth][id],
			lastMonth:         newUsers[idxLastMonth][id],
			rechargeToday:     recharges[idxToday][id],
			rechargeYesterday: recharges[idxYesterday][id],
		}
	}
	return result, nil
}
