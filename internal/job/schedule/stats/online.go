package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/infra/crontab/registry"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"
)

// 在线人数采样的任务标识与调度表达式（含秒的 6 段）：每 10 分钟整点触发
const (
	onlineName = "stats_online_active"
	onlineSpec = "0 */10 * * * *"
)

func init() {
	// 只登记构造方式，仓储与服务实例留待启动入口在数据库初始化后创建
	registry.Add(registry.Task{
		Name:  onlineName,
		Spec:  onlineSpec,
		Build: newOnlineOperation,
	})
}

// newOnlineOperation 构造在线人数采样任务，每 10 分钟把各业务员在线人数写入当日运营统计的活跃人数
func newOnlineOperation() (registry.Job, error) {
	online := svcStats.NewOnlineOperation(
		repoStats.NewStatsOperationRepository(),
		repoUser.NewUserRepository(),
	)
	return online.Run, nil
}
