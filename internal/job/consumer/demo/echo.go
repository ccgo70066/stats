// Package demo 测试用队列消费者声明，用于验证发布 → 消费链路
package demo

import (
	"context"
	"log"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/registry"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"
)

// echoQueue 回声测试队列名，全小写、下划线分隔
const echoQueue = "demo_echo"

func init() {
	// 只登记构造方式，处理所需依赖留待装配时创建
	registry.Add(registry.Consumer{Name: echoQueue, Build: newEcho})
}

// newEcho 构造回声测试消费者：打印消息体并落一条调试日志
func newEcho() (registry.Handler, error) {
	return func(ctx context.Context, body []byte) error {
		log.Printf("queue: 收到消息 [%s] %s", echoQueue, string(body))
		util.DebugLog(ctx, "queue", echoQueue, string(body))
		return nil
	}, nil
}
