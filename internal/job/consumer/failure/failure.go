// Package failure 队列消费者共用的「连续失败丢弃」工具
// 驱动只按处理函数的返回值决定重投还是确认，且重投时消息内容不变，服务端无从计数，
// 故计数落在消费者进程内存：达到上限时返回 nil，驱动据此确认投递即丢弃该消息
package failure

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/registry"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"
)

const (
	resetTTL      = 30 * time.Minute // 同一内容的失败计数静默超时，超时后重新从 1 开始计
	cacheCapacity = 1024             // 失败计数表容量上限，超限时先清理过期项
)

// entry 单条消息的失败计数与最近一次失败时间
type entry struct {
	count int
	at    time.Time
}

// Limiter 按消息内容统计连续失败次数，达到上限后丢弃消息
// 局限：进程内存计数，服务重启或多实例部署时各自独立计数，
// 最坏情况是同一条消息被重试「实例数 × 上限」次
type Limiter struct {
	queue string
	limit int
	mu    sync.Mutex
	items map[string]entry
}

// New 创建指定队列的连续失败丢弃器，limit 为丢弃阈值（须为正数）
func New(queue string, limit int) *Limiter {
	return &Limiter{queue: queue, limit: limit, items: make(map[string]entry)}
}

// Wrap 包裹处理函数：成功清除计数，失败累加计数并在未达上限时原样返回错误交由驱动重投，
// 达到上限则记录日志后返回 nil 丢弃消息；处理内的 panic 也转为错误纳入计数，
// 避免 panic 的消息绕开丢弃策略被无限重投
func (l *Limiter) Wrap(h registry.Handler) registry.Handler {
	return func(ctx context.Context, body []byte) (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("consumer %s panicked while handling message: %v", l.queue, r)
			}
			err = l.dropAfterFailures(ctx, body, err)
		}()
		return h(ctx, body)
	}
}

// dropAfterFailures 判定失败是否已达丢弃上限并返回处理函数最终应返回的错误
func (l *Limiter) dropAfterFailures(ctx context.Context, body []byte, err error) error {
	key := failureKey(body)
	if err == nil {
		l.clear(key)
		return nil
	}
	fails := l.record(key)
	if fails < l.limit {
		return err
	}
	l.clear(key)
	log.Printf("queue: 消费者 %s 消息连续 %d 次处理失败，丢弃: %s（最后错误: %v）", l.queue, fails, string(body), err)
	// 丢弃记录属于排查用途，消费上下文被取消（服务停止）时同样要落库
	util.DebugLog(context.WithoutCancel(ctx), "queue", l.queue,
		fmt.Sprintf("连续 %d 次处理失败，丢弃消息: %s，最后错误: %v", fails, string(body), err))
	return nil
}

// failureKey 消息体的连续失败计数键，取内容 SHA256 摘要，避免超长报文当键占用内存
func failureKey(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// record 累加指定消息的连续失败次数并返回累计值，静默超时后重新从 1 开始计
func (l *Limiter) record(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.items) >= cacheCapacity {
		l.evictLocked(time.Now())
	}
	item := l.items[key]
	if !item.at.IsZero() && time.Since(item.at) > resetTTL {
		item = entry{}
	}
	item.count++
	item.at = time.Now()
	l.items[key] = item
	return item.count
}

// clear 清除指定消息的计数，成功处理与丢弃后都要调用以保证「连续」语义
func (l *Limiter) clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.items, key)
}

// evictLocked 控制计数表体量：先清理静默超时的项，仍满则整体清空，
// 调用方须已持有锁。清空只会让正在失败的消息重新从 1 计数，不致错乱写入
func (l *Limiter) evictLocked(now time.Time) {
	for key, item := range l.items {
		if now.Sub(item.at) > resetTTL {
			delete(l.items, key)
		}
	}
	if len(l.items) >= cacheCapacity {
		clear(l.items)
	}
}
