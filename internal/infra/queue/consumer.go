package queue

import (
	"context"
	"log"

	"github.com/ai-go-hub/ai-go-admin/pkg/util"
)

// registerConsumers 集中注册代码内置的消费者，在 Start 时统一装载（同 crontab 静态注册模式）
// 业务消费者在此追加注册；name 全小写、下划线分隔
func registerConsumers() {
	// demo 示例消费者：仅打印日志，用于验证发布 → 消费链路
	_ = Register("demo", func(ctx context.Context, body []byte) error {
		log.Printf("queue: 收到消息 [demo] %s", string(body))
		util.DebugLog(ctx, "queue", "demo", string(body))
		return nil
	})
}
