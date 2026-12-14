// Package stats 推广统计域的定时任务声明
package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/infra/crontab/registry"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"
)

// 每日推广统计的任务标识与调度表达式（含秒的 6 段）：每日 0 点 0 分 1 秒
const (
	dailyPromotionName = "stats_daily_promotion"
	dailyPromotionSpec = "1 0 0 * * *"
	dailyAgentName     = "stats_daily_agent"
)

func init() {
	// 只登记构造方式，仓储与服务实例留待启动入口在数据库初始化后创建
	registry.Add(registry.Task{
		Name:  dailyPromotionName,
		Spec:  dailyPromotionSpec,
		Build: newDailyPromotion,
	})
	registry.Add(registry.Task{
		Name:  dailyAgentName,
		Spec:  dailyPromotionSpec,
		Build: newDailyAgent,
	})
}

// newDailyPromotion 构造每日推广统计任务
// 业务库仓储按 database.extra 中的实例装配，此处显式注入以保持分层依赖方向
func newDailyPromotion() (registry.Job, error) {
	daily := svcStats.NewDailyPromotion(
		repoStats.NewStatsPromotionRepository(),
		repoUser.NewUserRepository(),
		repoUser.NewRechargeRepository(),
	)
	return daily.Run, nil
}

// newDailyAgent 构造每日代理统计任务
// 装配方式与 newDailyPromotion 相同，归属键改为代理主键
func newDailyAgent() (registry.Job, error) {
	daily := svcStats.NewDailyAgent(
		repoStats.NewStatsAgentRepository(),
		repoUser.NewUserRepository(),
		repoUser.NewRechargeRepository(),
	)
	return daily.Run, nil
}
