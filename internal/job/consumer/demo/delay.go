package demo

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/registry"
)

// delayQueue 延时测试队列名，全小写、下划线分隔
const delayQueue = "demo_delay"

func init() {
	registry.Add(registry.Consumer{Name: delayQueue, Build: newDelay})
}

// newDelay 构造延时测试消费者：消息体形如「投递毫秒时间戳|计划延时毫秒|正文」，
// 打印实际等待时长与计划延时的偏差，用于验证延时消息的移仓与消费链路
func newDelay() (registry.Handler, error) {
	return func(_ context.Context, body []byte) error {
		text := string(body)
		log.Printf("queue: 收到消息 [%s] %s", delayQueue, text)
		sent, plan, ok := parseDelayBody(text)
		if !ok {
			return nil
		}
		lag := time.Since(sent).Milliseconds()
		log.Printf("queue: 延时消息 [%s] 计划延时 %dms，实际等待 %dms，偏差 %dms", delayQueue, plan, lag, lag-plan)
		return nil
	}, nil
}

// parseDelayBody 解析延时消息体，格式不符时返回 ok=false（视为普通消息，只记录不比对）
func parseDelayBody(body string) (sent time.Time, plan int64, ok bool) {
	parts := strings.SplitN(body, "|", 3)
	if len(parts) < 2 {
		return time.Time{}, 0, false
	}
	ms, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil {
		return time.Time{}, 0, false
	}
	plan, err = strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err != nil {
		return time.Time{}, 0, false
	}
	return time.UnixMilli(ms), plan, true
}
