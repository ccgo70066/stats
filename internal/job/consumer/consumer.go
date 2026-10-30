// Package consumer 队列消费者清单，与同层的定时任务清单 internal/job/schedule 并列
package consumer

import (
	// 空白导入触发子目录 init() 自动登记队列消费者，新增声明子包时在此加一行
	_ "github.com/ai-go-hub/ai-go-admin/internal/job/consumer/demo"
	_ "github.com/ai-go-hub/ai-go-admin/internal/job/consumer/promotion"
	_ "github.com/ai-go-hub/ai-go-admin/internal/job/consumer/stats"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/registry"
)

// Setup 把全部已登记的队列消费者装配到队列服务
// 须在配置 / 数据库初始化之后、queue.Manager().Start() 之前调用
func Setup(r registry.Registrar) error {
	return registry.Setup(r)
}
