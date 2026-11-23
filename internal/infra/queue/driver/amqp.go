package driver

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// AMQPHandler AMQP 队列消息处理函数
type AMQPHandler func(ctx context.Context, body []byte) error

// AMQPOptions AMQP 驱动构造参数
type AMQPOptions struct {
	Host     string
	Port     int
	User     string
	Password string
	VHost    string // 虚拟主机，为空时回退 /
	Prefix   string // 队列名前缀，避免共用实例时冲突
}

// amqpPrefetch 单个消费通道的预取数量，限制未确认消息堆积在消费端
const amqpPrefetch = 8

// AMQPDriver 队列 AMQP（RabbitMQ）驱动
// 即时消息经默认 direct exchange 投递主队列（routing key 即队列名）；
// 延时消息采用 TTL + DLX 方案：投递到按延迟档位（毫秒数）划分的延时队列，
// 到期后经死信交换机路由回主队列，无需服务端安装延时插件。
// 注意：同一延时队列内消息按队头阻塞原则到期，故每个延迟档位单独建队列，保证队列内 TTL 一致。
type AMQPDriver struct {
	opts AMQPOptions
	mu   sync.Mutex
	conn *amqp.Connection
}

// NewAMQP 创建 AMQP 驱动
func NewAMQP(opts AMQPOptions) *AMQPDriver {
	if opts.VHost == "" {
		opts.VHost = "/"
	}
	if !strings.HasPrefix(opts.VHost, "/") {
		opts.VHost = "/" + opts.VHost
	}
	opts.Prefix = strings.Trim(opts.Prefix, ":")
	return &AMQPDriver{opts: opts}
}

// dsn 拼接 AMQP 连接串
func (d *AMQPDriver) dsn() string {
	return fmt.Sprintf("amqp://%s:%s@%s:%d%s", d.opts.User, d.opts.Password, d.opts.Host, d.opts.Port, d.opts.VHost)
}

// connection 获取或重建共享连接
func (d *AMQPDriver) connection() (*amqp.Connection, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil && !d.conn.IsClosed() {
		return d.conn, nil
	}
	conn, err := amqp.Dial(d.dsn())
	if err != nil {
		return nil, fmt.Errorf("connect RabbitMQ: %w", err)
	}
	d.conn = conn
	return conn, nil
}

// Publish 立即投递消息（经默认交换机路由至主队列）
func (d *AMQPDriver) Publish(ctx context.Context, name string, body []byte) error {
	conn, err := d.connection()
	if err != nil {
		return err
	}
	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open publish channel: %w", err)
	}
	defer ch.Close()
	queue := AMQPQueueName(d.opts.Prefix, name)
	if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare queue %s: %w", queue, err)
	}
	return ch.PublishWithContext(ctx, "", queue, false, false, amqp.Publishing{
		DeliveryMode: amqp.Persistent,
		Body:         body,
	})
}

// PublishDelay 延时投递消息：投递到以延迟毫秒数划分档位的延时队列，
// 消息在队列内等待 TTL 到期后经死信交换机投回主队列
func (d *AMQPDriver) PublishDelay(ctx context.Context, name string, body []byte, delay time.Duration) error {
	conn, err := d.connection()
	if err != nil {
		return err
	}
	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open publish channel: %w", err)
	}
	defer ch.Close()

	queue := AMQPQueueName(d.opts.Prefix, name)
	// 死信回投主队列需经同名自定义 direct 交换机，默认交换机无法定向到队列
	dlx := queue + ".delay.exchange"
	if err := ch.ExchangeDeclare(dlx, amqp.ExchangeDirect, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare delay exchange %s: %w", dlx, err)
	}
	// 延时队列：TTL 即延迟档位，到期消息死信投递主队列
	delayQueue := queue + ".delay." + strconv.FormatInt(delay.Milliseconds(), 10)
	arguments := amqp.Table{
		"x-message-ttl":             int32(delay.Milliseconds()),
		"x-dead-letter-exchange":    dlx,
		"x-dead-letter-routing-key": queue,
	}
	if _, err := ch.QueueDeclare(delayQueue, true, false, false, false, arguments); err != nil {
		return fmt.Errorf("declare delay queue %s: %w", delayQueue, err)
	}
	// 主队列需绑定到延时交换机才能接收死信回投
	if err := ch.QueueBind(queue, queue, dlx, true, nil); err != nil {
		return fmt.Errorf("bind main queue %s: %w", queue, err)
	}
	return ch.PublishWithContext(ctx, dlx, delayQueue, false, false, amqp.Publishing{
		DeliveryMode: amqp.Persistent,
		Body:         body,
	})
}

// Consume 消费指定队列并阻塞直到 ctx 取消：workers 个消费协程 + 派发协程 + 连接健康检查协程
func (d *AMQPDriver) Consume(ctx context.Context, name string, h AMQPHandler, workers int) error {
	if workers <= 0 {
		workers = 1
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	conn, err := d.connection()
	if err != nil {
		return err
	}

	queue := AMQPQueueName(d.opts.Prefix, name)

	// 连接断开时通知上层重启消费
	errCh := make(chan error, 1)
	notifyClose := make(chan *amqp.Error, 1)
	conn.NotifyClose(notifyClose)
	go func() {
		if e, ok := <-notifyClose; ok && e != nil {
			select {
			case errCh <- fmt.Errorf("RabbitMQ connection lost: %w", e):
			default:
			}
		}
	}()

	results := make(chan amqp.Delivery)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := d.consumeWorker(ctx, conn, queue, results); err != nil && ctx.Err() == nil {
				select {
				case errCh <- err:
				default:
				}
				cancel()
			}
		}()
	}

	// 派发给 handler，处理完成后 Ack / Nack（并发度等于 workers）
	dispatchDone := make(chan struct{})
	go func() {
		defer close(dispatchDone)
		for msg := range results {
			if h(ctx, msg.Body) != nil && ctx.Err() == nil {
				// 处理失败重新入队
				_ = msg.Nack(false, true)
				continue
			}
			_ = msg.Ack(false)
		}
	}()

	var consumeErr error
	select {
	case <-ctx.Done():
		// 外部取消（服务停止）：正常退出，不视为错误
	case err := <-errCh:
		consumeErr = err
	}
	cancel()
	wg.Wait()      // 全部消费协程退出后
	close(results) // 结束派发协程
	<-dispatchDone
	return consumeErr
}

// consumeWorker 单个消费协程：声明队列并持久订阅，投递经 results 交给派发协程
func (d *AMQPDriver) consumeWorker(ctx context.Context, conn *amqp.Connection, queue string, results chan<- amqp.Delivery) error {
	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("open consume channel: %w", err)
	}
	defer ch.Close()
	if err := ch.Qos(amqpPrefetch, 0, false); err != nil {
		return fmt.Errorf("set QoS: %w", err)
	}
	if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare queue %s: %w", queue, err)
	}
	msgs, err := ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("subscribe queue %s: %w", queue, err)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-msgs:
			if !ok {
				return fmt.Errorf("consumer channel of queue %s is closed", queue)
			}
			select {
			case results <- msg:
			case <-ctx.Done():
				return nil
			}
		}
	}
}

// Close 关闭共享连接
func (d *AMQPDriver) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil && !d.conn.IsClosed() {
		return d.conn.Close()
	}
	d.conn = nil
	return nil
}

// AMQPQueueName 队列名：{prefix}_{name}
func AMQPQueueName(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "_" + name
}

// AMQPTrimPrefix 去除队列名前缀
func AMQPTrimPrefix(prefix, queue string) string {
	if prefix == "" {
		return queue
	}
	return strings.TrimPrefix(queue, prefix+"_")
}
