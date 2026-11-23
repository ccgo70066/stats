package stats

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
)

// DailyPromotion 每日推广统计：把各业务员的分成与团队数据汇总成一行写入推广统计表
// 业务员与等级位于主库，用户与充值订单位于外部业务库，跨库无法直接 JOIN，
// 故业务库按业务员编码先聚合，再在内存中与业务员记录对齐（对账口径与用户 / 充值列表一致）
type DailyPromotion struct {
	repo         *repoStats.StatsPromotionRepository
	userRepo     *repoUser.UserRepository
	rechargeRepo *repoUser.RechargeRepository
}

// NewDailyPromotion 创建每日推广统计实例
// 业务库仓储按 database.extra 中的实例装配，由调用方注入以保持分层依赖方向
func NewDailyPromotion(repo *repoStats.StatsPromotionRepository, userRepo *repoUser.UserRepository, rechargeRepo *repoUser.RechargeRepository) *DailyPromotion {
	return &DailyPromotion{repo: repo, userRepo: userRepo, rechargeRepo: rechargeRepo}
}

// Run 以当前时间为基准执行一次统计，供定时任务直接挂载
func (d *DailyPromotion) Run(ctx context.Context) error {
	return d.Collect(ctx, time.Now())
}

// Collect 以运行时间为基准统计前一日（统计日）并落库，供定时任务直接挂载
func (d *DailyPromotion) Collect(ctx context.Context, now time.Time) error {
	return d.collectWindow(ctx, newDayWindow(now))
}

// CollectDate 重跑指定统计日的推广统计，供补算历史天调用
// day 为统计日（自动归一到当日零点）；落库幂等，先清理该日给定业务员旧行再整批写入
func (d *DailyPromotion) CollectDate(ctx context.Context, day time.Time) error {
	return d.collectWindow(ctx, newDayWindowFromDay(dayStart(day)))
}

// collectWindow 按给定统计窗口汇总各业务员的分成与团队数据并落库
// 先取主库业务员与等级比例，再按窗口从业务库聚合同名数据，最后交给 collectWith 落库
func (d *DailyPromotion) collectWindow(ctx context.Context, w dayWindow) error {
	channels, err := gorm.G[model.PromotionChannel](database.DB().WithContext(ctx)).Find(ctx)
	if err != nil {
		return fmt.Errorf("query promoter: %w", err)
	}
	if len(channels) == 0 {
		return nil
	}

	rates, err := giveRateByLevel(ctx)
	if err != nil {
		return err
	}
	team, err := d.loadChannelData(ctx, w)
	if err != nil {
		return err
	}
	return d.collectWith(ctx, w, channels, rates, team)
}

// collectWith 用给定的业务员与团队聚合结果落库统计日行
// 与 collectWindow 拆分为两层，使逐日定时任务与一次取回整段区间的统计重构共用同一套行组装与写入口径
func (d *DailyPromotion) collectWith(ctx context.Context, w dayWindow, channels []model.PromotionChannel, rates map[int64]float64, team map[string]teamData) error {
	rows := make([]model.StatsPromotion, 0, len(channels))
	channelIDs := make([]int64, 0, len(channels))
	for _, ch := range channels {
		channelIDs = append(channelIDs, int64(ch.ID))
		rows = append(rows, buildDailyRow(ch, w, rates, team))
	}

	// 先清理统计日已有的行再整批写入，保证任务重跑结果一致
	return d.repo.ReplaceDaily(ctx, w.day, channelIDs, rows)
}

// dayWindow 一次统计用到的各时间窗口，均为左闭右开
type dayWindow struct {
	day       time.Time // 统计日零点，即运行日的前一天
	next      time.Time // 统计日次日零点，各「当日」窗口的右开边界
	prev      time.Time // 统计日前一天零点
	month     time.Time // 统计日所在月份一号零点
	lastMonth time.Time // 统计日前一个月份一号零点
}

// newDayWindow 以运行时间为基准推算各统计窗口（统计日取运行日前一天）
func newDayWindow(now time.Time) dayWindow {
	return newDayWindowFromDay(dayStart(now).AddDate(0, 0, -1))
}

// newDayWindowFromDay 以给定统计日零点为基准推算各统计窗口
func newDayWindowFromDay(day time.Time) dayWindow {
	month := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location())
	return dayWindow{
		day:       day,
		next:      day.AddDate(0, 0, 1),
		prev:      day.AddDate(0, 0, -1),
		month:     month,
		lastMonth: month.AddDate(0, -1, 0),
	}
}

// userPeriods 新增人数依次对应的窗口：统计日、统计日前一天、本月、上月
func (w dayWindow) userPeriods() []repoUser.Period {
	return []repoUser.Period{
		{From: w.day, To: w.next},
		{From: w.prev, To: w.day},
		{From: w.month, To: w.next},
		{From: w.lastMonth, To: w.month},
	}
}

// rechargePeriods 团队充值依次对应的窗口：统计日、统计日前一天
func (w dayWindow) rechargePeriods() []repoUser.Period {
	return []repoUser.Period{
		{From: w.day, To: w.next},
		{From: w.prev, To: w.day},
	}
}

// 新增人数与团队充值结果数组的下标，与 dayWindow 的窗口顺序一致
const (
	idxToday = iota
	idxYesterday
	idxMonth
	idxLastMonth
)

// teamData 单个归属对象（业务员或代理）在业务库侧的聚合结果
// 模型中「今日 / 昨日」的相对口径以统计日为基准：今日 = 统计日当天，昨日 = 统计日前一天；
// 本月 = 统计日所在月份截至统计日结束，上月 = 上一个自然月整月；total 为全量在册用户数
type teamData struct {
	total             int64   // 在册用户数
	today             int64   // 统计日新增
	yesterday         int64   // 统计日前一天新增
	month             int64   // 本月新增
	lastMonth         int64   // 上月新增
	rechargeToday     float64 // 统计日团队充值
	rechargeYesterday float64 // 统计日前一天团队充值
}

// loadChannelData 按业务员编码聚合业务库的用户与充值数据
// 仓储已剔除未挂业务员（编码为空）的散客，避免无编码的业务员误取其数据
func (d *DailyPromotion) loadChannelData(ctx context.Context, w dayWindow) (map[string]teamData, error) {
	totals, err := d.userRepo.CountUsersByChannel(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("count active promoter users: %w", err)
	}

	userPeriods := w.userPeriods()
	newUsers := make([]map[string]int64, 0, len(userPeriods))
	for i := range userPeriods {
		counts, err := d.userRepo.CountUsersByChannel(ctx, &userPeriods[i])
		if err != nil {
			return nil, fmt.Errorf("count new promoter users: %w", err)
		}
		newUsers = append(newUsers, counts)
	}

	rechargePeriods := w.rechargePeriods()
	recharges := make([]map[string]float64, 0, len(rechargePeriods))
	for i := range rechargePeriods {
		amounts, err := d.rechargeRepo.SumRechargeByChannel(ctx, &rechargePeriods[i])
		if err != nil {
			return nil, fmt.Errorf("count promoter team recharges: %w", err)
		}
		recharges = append(recharges, amounts)
	}

	// 业务员编码取各窗口聚合结果的并集，某业务员在某个窗口内无数据时按零值补齐
	codes := make(map[string]struct{}, len(totals))
	for code := range totals {
		codes[code] = struct{}{}
	}
	for _, counts := range newUsers {
		for code := range counts {
			codes[code] = struct{}{}
		}
	}
	for _, amounts := range recharges {
		for code := range amounts {
			codes[code] = struct{}{}
		}
	}

	result := make(map[string]teamData, len(codes))
	for code := range codes {
		result[code] = teamData{
			total:             totals[code],
			today:             newUsers[idxToday][code],
			yesterday:         newUsers[idxYesterday][code],
			month:             newUsers[idxMonth][code],
			lastMonth:         newUsers[idxLastMonth][code],
			rechargeToday:     recharges[idxToday][code],
			rechargeYesterday: recharges[idxYesterday][code],
		}
	}
	return result, nil
}

// buildDailyRow 汇总单个业务员的统计行
// 团队数据按业务员编码匹配，编码为空或业务库无对应数据时各项取零值
func buildDailyRow(ch model.PromotionChannel, w dayWindow, rates map[int64]float64, team map[string]teamData) model.StatsPromotion {
	code := strings.TrimSpace(util.FromPtr(ch.Code))
	data := team[code]

	return model.StatsPromotion{
		ChannelID:         util.Ptr(int64(ch.ID)),
		Date:              util.Ptr(w.day),
		ShareRate:         util.Ptr(rates[int64(util.FromPtr(ch.Level))]),
		TotalAmount:       util.Ptr(ch.TotalAmount),
		Amount:            util.Ptr(ch.Balance),
		TodayRecharge:     util.Ptr(data.rechargeToday),
		YesterdayRecharge: util.Ptr(data.rechargeYesterday),
		Count:             util.Ptr(data.total),
		TodayCount:        util.Ptr(int(data.today)),
		YesterdayCount:    util.Ptr(int(data.yesterday)),
		MonthCount:        util.Ptr(int(data.month)),
		LastMonthCount:    util.Ptr(int(data.lastMonth)),
	}
}

// giveRateByLevel 业务员等级 → 分成比例，取自等级配置的赠送比例
// 仅取启用（status=true）的等级，与充值结算 giveRateOfLevel 口径保持一致；
// 等级未在配置表内或已禁用（含未定级）时取不到比例，由调用方按零值处理
func giveRateByLevel(ctx context.Context) (map[int64]float64, error) {
	levels, err := gorm.G[model.PromotionLevel](database.DB().WithContext(ctx)).
		Where("status = ?", true).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query promoter level: %w", err)
	}

	rates := make(map[int64]float64, len(levels))
	for _, lv := range levels {
		rates[lv.Level] = lv.GiveRate
	}
	return rates, nil
}
