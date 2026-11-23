// Package queue 提供消息队列能力，通过 Driver 接口抽象队列后端（redis / amqp），
// 支持普通发布与延时发布，切换驱动只需修改配置 queue.driver
package queue

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/driver"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/registry"
)

// Handler 消息处理函数，返回 error 时由具体驱动决定重试策略（如 AMQP 会重新入队）
// 指向登记表包的类型别名：两者是同一类型，使 *Service 直接满足 registry.Registrar，装配无需适配层
type Handler = registry.Handler

// Driver 队列驱动接口
type Driver interface {
	// Publish 立即投递消息到指定队列
	Publish(ctx context.Context, name string, body []byte) error
	// PublishDelay 延时投递消息，delay 为相对延迟时长，到期后消息方可被消费
	PublishDelay(ctx context.Context, name string, body []byte, delay time.Duration) error
	// Consume 消费指定队列并阻塞，直到 ctx 取消后优雅退出（等待处理中的消息完成）
	Consume(ctx context.Context, name string, h Handler) error
	// Close 释放驱动底层连接资源
	Close() error
}

// Register 向全局队列服务注册消费处理器
// 业务消费者应在声明层 internal/job/consumer/<域> 登记（经 internal/infra/queue/registry），由启动入口统一装配，勿在业务代码里直接调用
func Register(name string, h Handler) error {
	return Manager().Register(name, h)
}

// Publish 按配置驱动立即投递消息
func Publish(ctx context.Context, name string, body []byte) error {
	return Manager().Publish(ctx, name, body)
}

// PublishDelay 按配置驱动延时投递消息，到期后方可被消费
func PublishDelay(ctx context.Context, name string, body []byte, delay time.Duration) error {
	return Manager().PublishDelay(ctx, name, body, delay)
}

// Service 队列服务：管理 handler 注册与消费协程生命周期
type Service struct {
	mu       sync.Mutex
	driver   Driver
	stopped  bool
	cancel   context.CancelFunc // 消费上下文取消函数，Stop 时先取消再释放驱动
	handlers map[string]Handler
}

// NewService 创建队列服务
func NewService() *Service {
	return &Service{handlers: make(map[string]Handler)}
}

// Register 注册队列消费处理器，重复注册保留首个；name 全小写、下划线分隔，非法名称忽略并返回错误
func (s *Service) Register(name string, h Handler) error {
	if name == "" || h == nil {
		return fmt.Errorf("register queue handler failed: queue name or handler is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.handlers[name]; exists {
		return fmt.Errorf("handler of queue %s already registered, ignore this registration", name)
	}
	s.handlers[name] = h
	return nil
}

// Publish 按配置驱动立即投递消息
func (s *Service) Publish(ctx context.Context, name string, body []byte) error {
	d, err := s.getDriver()
	if err != nil {
		return err
	}
	return d.Publish(ctx, name, body)
}

// PublishDelay 按配置驱动延时投递消息，到期后方可被消费
func (s *Service) PublishDelay(ctx context.Context, name string, body []byte, delay time.Duration) error {
	if delay <= 0 {
		return s.Publish(ctx, name, body)
	}
	d, err := s.getDriver()
	if err != nil {
		return err
	}
	return d.PublishDelay(ctx, name, body, delay)
}

// Start 启动全部已注册队列的消费协程；配置 queue.enabled 关闭时不启动消费
// 消费者由启动入口经 registry 装配（同 crontab），须先装配再调用本方法
// 内部自派生消费上下文，错误仅记录日志，与 crontab.Start 同样无需调用方处理
func (s *Service) Start() {
	if !config.Get().Queue.Enabled {
		return
	}
	d, err := s.getDriver()
	if err != nil {
		log.Printf("queue: 初始化队列驱动失败: %v", err)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancel = cancel
	for name, h := range s.handlers {
		go func(name string, h Handler) {
			for {
				// 单队列消费异常退出时自动重连重启，间隔 3 秒
				if err := d.Consume(ctx, name, h); err != nil && ctx.Err() == nil {
					log.Printf("queue: 队列 %s 消费异常: %v，3 秒后重启", name, err)
					select {
					case <-ctx.Done():
					case <-time.After(3 * time.Second):
					}
					continue
				}
				return
			}
		}(name, h)
	}
}

// Stop 停止消费并释放驱动资源，幂等可重复调用
func (s *Service) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	// 先取消消费上下文使协程优雅退出，再关闭驱动连接
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.driver == nil {
		return nil
	}
	d := s.driver
	s.driver = nil
	return d.Close()
}

// getDriver 懒初始化并返回当前驱动
func (s *Service) getDriver() (Driver, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.driver != nil {
		return s.driver, nil
	}
	if s.stopped {
		return nil, fmt.Errorf("queue service stopped")
	}
	d, err := NewDriver()
	if err != nil {
		return nil, err
	}
	s.driver = d
	return d, nil
}

// redisAdapter 将 Redis 驱动适配为 Driver 接口，注入配置的 worker 数
type redisAdapter struct {
	d       *driver.RedisDriver
	workers int
}

func (a *redisAdapter) Publish(ctx context.Context, name string, body []byte) error {
	return a.d.Publish(ctx, name, body)
}

func (a *redisAdapter) PublishDelay(ctx context.Context, name string, body []byte, delay time.Duration) error {
	return a.d.PublishDelay(ctx, name, body, delay)
}

func (a *redisAdapter) Consume(ctx context.Context, name string, h Handler) error {
	return a.d.Consume(ctx, name, driver.RedisHandler(h), a.workers)
}

func (a *redisAdapter) Close() error {
	return a.d.Close()
}

// amqpAdapter 将 AMQP 驱动适配为 Driver 接口，注入配置的 worker 数
type amqpAdapter struct {
	d       *driver.AMQPDriver
	workers int
}

func (a *amqpAdapter) Publish(ctx context.Context, name string, body []byte) error {
	return a.d.Publish(ctx, name, body)
}

func (a *amqpAdapter) PublishDelay(ctx context.Context, name string, body []byte, delay time.Duration) error {
	return a.d.PublishDelay(ctx, name, body, delay)
}

func (a *amqpAdapter) Consume(ctx context.Context, name string, h Handler) error {
	return a.d.Consume(ctx, name, driver.AMQPHandler(h), a.workers)
}

func (a *amqpAdapter) Close() error {
	return a.d.Close()
}

// NewDriver 根据配置 queue.driver 创建队列驱动
func NewDriver() (Driver, error) {
	cfg := config.Get().Queue
	workers := cfg.Workers
	if workers <= 0 {
		workers = 1
	}
	switch resolveDriverName(cfg.Driver) {
	case "redis":
		return &redisAdapter{
			d: driver.NewRedis(driver.RedisOptions{
				Host:         cfg.Redis.Host,
				Port:         cfg.Redis.Port,
				Password:     cfg.Redis.Password,
				DB:           cfg.Redis.DB,
				Prefix:       cfg.Prefix,
				PollInterval: time.Duration(cfg.Redis.PollInterval) * time.Second,
			}),
			workers: workers,
		}, nil
	case "amqp", "rabbitmq":
		return &amqpAdapter{
			d: driver.NewAMQP(driver.AMQPOptions{
				Host:     cfg.AMQP.Host,
				Port:     cfg.AMQP.Port,
				User:     cfg.AMQP.User,
				Password: cfg.AMQP.Password,
				VHost:    cfg.AMQP.VHost,
				Prefix:   cfg.Prefix,
			}),
			workers: workers,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported queue driver: %s", cfg.Driver)
	}
}

// resolveDriverName 归一化驱动名称：去除首尾空白并转小写，为空时回退到 redis
func resolveDriverName(name string) string {
	if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
		return name
	}
	return "redis"
}

// ==================== 全局单例 ====================

var (
	instance *Service
	once     sync.Once
)

// Manager 返回全局队列服务实例
func Manager() *Service {
	once.Do(func() {
		instance = NewService()
	})
	return instance
}
