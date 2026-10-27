// Package driver 队列驱动实现，不依赖 config 包，参数统一由上层构造时传入
package driver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisHandler Redis 队列消息处理函数
type RedisHandler func(ctx context.Context, body []byte) error

// RedisOptions Redis 驱动构造参数
type RedisOptions struct {
	Host         string
	Port         int
	Password     string
	DB           int
	Prefix       string        // key 前缀，避免共用实例时冲突
	PollInterval time.Duration // 延时消息轮询移仓间隔，<=0 时回退 1 秒
}

// RedisDriver 队列 Redis 驱动
// 就绪消息存 LIST（{prefix}:{name}），延时消息存 ZSET（{prefix}:{name}:delay，score 为到期毫秒时间戳），
// 后台轮询协程将到期消息移入就绪 LIST
type RedisDriver struct {
	client *redis.Client
	prefix string
	poll   time.Duration
}

// NewRedis 创建 Redis 驱动
func NewRedis(opts RedisOptions) *RedisDriver {
	if opts.PollInterval <= 0 {
		opts.PollInterval = time.Second
	}
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", opts.Host, opts.Port),
		Password: opts.Password,
		DB:       opts.DB,
	})
	return &RedisDriver{
		client: client,
		prefix: strings.Trim(opts.Prefix, ":"),
		poll:   opts.PollInterval,
	}
}

// Publish 立即投递消息（RPUSH 至就绪 LIST）
func (d *RedisDriver) Publish(ctx context.Context, name string, body []byte) error {
	return d.client.RPush(ctx, ListKey(d.prefix, name), body).Err()
}

// PublishDelay 延时投递消息（ZADD 至延时 ZSET，score 为到期时间戳）
func (d *RedisDriver) PublishDelay(ctx context.Context, name string, body []byte, delay time.Duration) error {
	due := time.Now().Add(delay).UnixMilli()
	return d.client.ZAdd(ctx, DelayKey(d.prefix, name), redis.Z{Score: float64(due), Member: body}).Err()
}

// Consume 消费指定队列并阻塞直到 ctx 取消：1 个移仓协程 + workers 个 BRPOP 消费协程
func (d *RedisDriver) Consume(ctx context.Context, name string, h RedisHandler, workers int) error {
	if workers <= 0 {
		workers = 1
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	list := ListKey(d.prefix, name)

	// 延时消息移仓协程
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		d.pollDelay(ctx, name)
	}()

	// 就绪消息消费协程，BRPOP 阻塞超时取轮询间隔以便取消检查
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				vals, err := d.client.BRPop(ctx, d.poll, list).Result()
				switch {
				case errors.Is(err, redis.Nil): // 超时未取到消息，正常现象
					continue
				case err != nil:
					if ctx.Err() != nil {
						return
					}
					continue
				default:
					if err := h(ctx, []byte(vals[1])); err != nil && ctx.Err() == nil {
						// 处理失败重新入队，避免消息丢失
						_ = d.client.RPush(context.WithoutCancel(ctx), list, vals[1]).Err()
					}
				}
			}
		}()
	}
	wg.Wait()
	return ctx.Err()
}

// Close 释放驱动连接资源
func (d *RedisDriver) Close() error {
	return d.client.Close()
}

// pollDelay 周期扫描延时 ZSET，将到期消息移入就绪 LIST
func (d *RedisDriver) pollDelay(ctx context.Context, name string) {
	ticker := time.NewTicker(d.poll)
	defer ticker.Stop()
	list := ListKey(d.prefix, name)
	delay := DelayKey(d.prefix, name)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.moveDue(ctx, list, delay)
		}
	}
}

// moveDue 将 score <= 当前时间的到期延时消息移入就绪 LIST，先到期先移入
func (d *RedisDriver) moveDue(ctx context.Context, list, delay string) {
	now := time.Now().UnixMilli()
	members, err := d.client.ZRangeByScore(ctx, delay, &redis.ZRangeBy{
		Min: "-inf",
		Max: fmt.Sprintf("%d", now),
	}).Result()
	if err != nil {
		return
	}
	for _, m := range members {
		// ZRem 返回 0 表示已被其他实例移走，跳过
		if removed, err := d.client.ZRem(ctx, delay, m).Result(); err != nil || removed == 0 {
			continue
		}
		if err := d.client.LPush(ctx, list, m).Err(); err != nil {
			// 入队失败回滚回延时集合（score 置为当前，即刻到期），下一轮重试
			_ = d.client.ZAdd(ctx, delay, redis.Z{Score: float64(now), Member: m}).Err()
		}
	}
}

// ListKey 就绪队列 key：{prefix}:{name}
func ListKey(prefix, name string) string {
	return joinName(prefix, name)
}

// DelayKey 延时队列 key：{prefix}:{name}:delay
func DelayKey(prefix, name string) string {
	return joinName(prefix, name) + ":delay"
}

// joinName 拼接前缀与队列名，前缀为空时直接返回队列名
func joinName(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + ":" + name
}
