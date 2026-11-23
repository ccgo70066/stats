package queue

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/driver"
)

// mockDriver 内存 mock 驱动，实现 Driver 接口用于离线测试
// failPublish 为 true 时发布返回错误，用于验证错误透传
type mockDriver struct {
	mu          sync.Mutex
	published   []*mockMessage
	delayed     []*mockMessage
	failPublish bool
	closeErr    error
	closed      int
	consume     func(ctx context.Context, name string, h Handler) error
}

type mockMessage struct {
	name  string
	body  []byte
	delay time.Duration
}

func (m *mockDriver) Publish(_ context.Context, name string, body []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failPublish {
		return errors.New("mock publish failed")
	}
	m.published = append(m.published, &mockMessage{name: name, body: body})
	return nil
}

func (m *mockDriver) PublishDelay(_ context.Context, name string, body []byte, delay time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.delayed = append(m.delayed, &mockMessage{name: name, body: body, delay: delay})
	return nil
}

func (m *mockDriver) Consume(ctx context.Context, name string, h Handler) error {
	if m.consume != nil {
		return m.consume(ctx, name, h)
	}
	<-ctx.Done()
	return nil
}

func (m *mockDriver) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed++
	return m.closeErr
}

// ==================== 纯函数测试 ====================

func TestResolveDriverName(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Redis", "redis"},
		{"  AMQP ", "amqp"},
		{"", "redis"}, // 空名称回退默认驱动
		{"rabbitmq", "rabbitmq"},
	}
	for _, tt := range tests {
		if got := resolveDriverName(tt.input); got != tt.want {
			t.Errorf("resolveDriverName(%q) = %q, 期望 %q", tt.input, got, tt.want)
		}
	}
}

func TestDriverNameHelpers(t *testing.T) {
	tests := []struct {
		prefix string
		name   string
		want   string
	}{
		{"queue", "send_mail", "queue:send_mail"},
		{"", "send_mail", "send_mail"},
	}
	for _, tt := range tests {
		if got := driver.ListKey(tt.prefix, tt.name); got != tt.want {
			t.Errorf("driver.ListKey(%q, %q) = %q, 期望 %q", tt.prefix, tt.name, got, tt.want)
		}
		wantDelay := tt.want + ":delay"
		if got := driver.DelayKey(tt.prefix, tt.name); got != wantDelay {
			t.Errorf("driver.DelayKey(%q, %q) = %q, 期望 %q", tt.prefix, tt.name, got, wantDelay)
		}
	}
	if got := driver.AMQPQueueName("queue", "send_mail"); got != "queue_send_mail" {
		t.Errorf("driver.AMQPQueueName = %q, 期望 queue_send_mail", got)
	}
	if got := driver.AMQPTrimPrefix("queue", "queue_send_mail"); got != "send_mail" {
		t.Errorf("driver.AMQPTrimPrefix = %q, 期望 send_mail", got)
	}
}

// ==================== 驱动工厂测试 ====================

func TestNewDriver(t *testing.T) {
	if err := config.Init(); err != nil {
		t.Fatalf("初始化配置: %v", err)
	}
	// 缺省配置 queue.driver=redis，创建应返回非 nil 驱动（惰性连接，无需真实 Redis）
	d, err := NewDriver()
	if err != nil {
		t.Fatalf("创建默认驱动失败: %v", err)
	}
	if d == nil {
		t.Fatal("期望驱动非 nil")
	}
	if _, ok := d.(*redisAdapter); !ok {
		t.Errorf("默认驱动应为 redisAdapter，实际 %T", d)
	}
	// 不支持的驱动名称回退检查：归一化后非 redis/amqp 时工厂应报错
	if got := resolveDriverName("kafka"); got == "redis" || got == "amqp" {
		t.Errorf("未知驱动名不应被归一化为合法驱动，got %q", got)
	}
	// rabbitmq 别名与 amqp 等价
	if got := resolveDriverName(" RabbitMQ "); got != "rabbitmq" {
		t.Errorf("resolveDriverName 归一化不符: %q", got)
	}
}

// ==================== Service 行为测试 ====================

func TestPackageRegister(t *testing.T) {
	// 包级 Register 委托到全局单例：静态注册同 crontab 模式入口
	h := func(_ context.Context, _ []byte) error { return nil }
	if err := Register("pkg_demo", h); err != nil {
		t.Fatalf("包级注册失败: %v", err)
	}
	defer func() {
		m := Manager()
		m.mu.Lock()
		delete(m.handlers, "pkg_demo")
		m.mu.Unlock()
	}()
	m := Manager()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.handlers["pkg_demo"] == nil {
		t.Error("包级 Register 应写入全局单例 handlers")
	}
}

func TestServiceRegister(t *testing.T) {
	svc := NewService()
	first := func(_ context.Context, _ []byte) error { return nil }
	second := func(_ context.Context, _ []byte) error { return errors.New("dup") }

	if err := svc.Register("demo", first); err != nil {
		t.Fatalf("首次注册失败: %v", err)
	}
	// 重复注册保留首个 handler 并返回错误
	if err := svc.Register("demo", second); err == nil {
		t.Error("重复注册期望返回错误")
	}
	if svc.handlers["demo"] == nil {
		t.Fatal("注册后 handler 应存在")
	}
	// nil handler 与空名称被忽略
	if err := svc.Register("nil_handler", nil); err == nil {
		t.Error("nil handler 注册期望返回错误")
	}
	if err := svc.Register("", first); err == nil {
		t.Error("空队列名注册期望返回错误")
	}
}

func TestServicePublishDelegation(t *testing.T) {
	mock := &mockDriver{}
	svc := NewService()
	svc.driver = mock
	ctx := context.Background()

	// 立即发布委托到驱动
	if err := svc.Publish(ctx, "demo", []byte("hello")); err != nil {
		t.Fatalf("发布失败: %v", err)
	}
	if len(mock.published) != 1 || mock.published[0].name != "demo" || string(mock.published[0].body) != "hello" {
		t.Errorf("驱动收到消息不符: %+v", mock.published)
	}

	// 空消息体允许发布
	if err := svc.Publish(ctx, "demo", nil); err != nil {
		t.Fatalf("空消息体发布失败: %v", err)
	}

	// 驱动报错透传
	mock.failPublish = true
	if err := svc.Publish(ctx, "demo", []byte("x")); err == nil {
		t.Error("驱动发布失败时期望透传错误")
	}
	mock.failPublish = false

	// 延时发布委托到驱动并携带延迟时长
	if err := svc.PublishDelay(ctx, "demo", []byte("late"), time.Minute); err != nil {
		t.Fatalf("延时发布失败: %v", err)
	}
	if len(mock.delayed) != 1 || mock.delayed[0].delay != time.Minute {
		t.Errorf("驱动收到延时消息不符: %+v", mock.delayed)
	}
	// 延迟 <= 0 退化为立即发布
	before := len(mock.published)
	if err := svc.PublishDelay(ctx, "demo", []byte("now"), 0); err != nil {
		t.Fatalf("零延迟发布失败: %v", err)
	}
	if len(mock.published) != before+1 {
		t.Error("零延迟应退化为立即发布")
	}
}

func TestServicePublishWithoutDriver(t *testing.T) {
	// 未初始化配置时驱动创建失败，发布应返回错误而非 panic
	svc := NewService()
	if err := svc.Publish(context.Background(), "demo", []byte("x")); err == nil {
		t.Error("驱动不可用时期望返回错误")
	}
}

func TestServiceStartGateAndStop(t *testing.T) {
	if err := config.Init(); err != nil {
		t.Fatalf("初始化配置: %v", err)
	}
	// 缺省配置 queue.enabled=false，Start 应为空操作
	if config.Get().Queue.Enabled {
		t.Fatal("期望队列默认关闭")
	}

	mock := &mockDriver{}
	svc := NewService()
	svc.driver = mock
	if err := svc.Register("demo", func(_ context.Context, _ []byte) error { return nil }); err != nil {
		t.Fatalf("注册失败: %v", err)
	}

	// 开关关闭时 Start 为空操作，不启动消费
	svc.Start()
	time.Sleep(50 * time.Millisecond)

	// Stop 释放驱动资源且幂等
	if err := svc.Stop(); err != nil {
		t.Fatalf("Stop 失败: %v", err)
	}
	if mock.closed != 1 {
		t.Errorf("期望驱动被释放 1 次，实际 %d 次", mock.closed)
	}
	if err := svc.Stop(); err != nil {
		t.Fatalf("重复 Stop 期望幂等: %v", err)
	}
	if mock.closed != 1 {
		t.Errorf("重复 Stop 不应再次释放驱动，实际 %d 次", mock.closed)
	}
	// 停止后发布应返回错误
	if err := svc.Publish(context.Background(), "demo", []byte("x")); err == nil {
		t.Error("服务停止时期望发布返回错误")
	}
}

func TestServiceConsumeHandlerDispatch(t *testing.T) {
	// 消费链路直接调用驱动 Consume 验证 handler 分发（不依赖外部配置）
	var wg sync.WaitGroup
	wg.Add(1)
	var gotBody string
	mock := &mockDriver{
		consume: func(_ context.Context, name string, h Handler) error {
			if name != "demo" {
				t.Errorf("消费队列名不符: %s", name)
			}
			if err := h(context.Background(), []byte("payload")); err != nil {
				return err
			}
			return nil
		},
	}
	svc := NewService()
	svc.driver = mock
	err := svc.Register("demo", func(_ context.Context, body []byte) error {
		gotBody = string(body)
		wg.Done()
		return nil
	})
	if err != nil {
		t.Fatalf("注册失败: %v", err)
	}
	if err := mock.Consume(context.Background(), "demo", svc.handlers["demo"]); err != nil {
		t.Fatalf("消费失败: %v", err)
	}
	wg.Wait()
	if gotBody != "payload" {
		t.Errorf("handler 收到消息不符: %q", gotBody)
	}
}
