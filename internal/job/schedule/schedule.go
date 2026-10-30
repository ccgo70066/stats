// Package schedule 定时任务清单，与同层的队列消费者清单 internal/job/consumer 并列
package schedule

import (
	// 空白导入触发子目录 init() 自动登记定时任务，新增任务子包时在此加一行
	_ "github.com/ai-go-hub/ai-go-admin/internal/job/schedule/stats"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/crontab/registry"
)

// Setup 把全部已登记的定时任务装配到调度器
// 须在配置 / 数据库初始化之后、调度器启动之前调用
func Setup(r registry.Registrar) error {
	return registry.Setup(r)
}
