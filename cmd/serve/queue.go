package serve

import (
	"fmt"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue"
	"github.com/ai-go-hub/ai-go-admin/internal/job/consumer"
)

// registerQueueConsumers 把各业务域登记的队列消费者装配到队列服务，须在数据库初始化之后、启动消费之前调用
func registerQueueConsumers() error {
	if err := consumer.Setup(queue.Manager()); err != nil {
		return fmt.Errorf("assemble queue consumers: %w", err)
	}
	return nil
}
