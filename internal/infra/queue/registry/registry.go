// Package registry 队列消费者登记表。
// 业务侧只把「队列名 + 构造方式」登记进来，由启动入口在基础设施就绪后统一装配到队列服务，
// 从而避免基础设施包反向依赖业务包。
//
// 与定时任务登记表 internal/infra/crontab/registry 同构：消费者声明子包只 import 本包，
// 不 import 清单包 internal/job/consumer，否则会与清单的空白导入成环。
package registry

import (
	"context"
	"fmt"
	"log"
)

// Handler 消息处理函数，返回 error 时由具体驱动决定重试策略（如 AMQP 会重新入队）
type Handler func(ctx context.Context, body []byte) error

// Consumer 一个已登记的队列消费者
// Build 必须延迟构造：init() 阶段数据库尚未初始化，仓储 / 服务实例只能在装配时创建
type Consumer struct {
	Name  string                  // 队列名，全小写、下划线分隔
	Build func() (Handler, error) // 构造消息处理函数
}

// Consumers 已登记的消费者列表，由各声明包通过 init() 填充
var Consumers []Consumer

// Add 声明包在 init() 中调用，把消费者登记进来
func Add(c Consumer) {
	Consumers = append(Consumers, c)
}

// Registrar 装配消费者所需的最小能力，*queue.Service 天然满足
// 用接口而非直接引入队列包，保证本包不依赖任何基础设施与业务包
type Registrar interface {
	Register(name string, h Handler) error
}

// Setup 依次构造处理函数并登记到队列服务，须在启动消费之前调用
func Setup(r Registrar) error {
	for _, c := range Consumers {
		h, err := c.Build()
		if err != nil {
			return fmt.Errorf("build queue consumer %s: %w", c.Name, err)
		}
		if err := r.Register(c.Name, safe(c.Name, h)); err != nil {
			return fmt.Errorf("register queue consumer %s: %w", c.Name, err)
		}
	}
	return nil
}

// safe 兜住处理函数内的 panic 并转为错误，交由驱动的重试策略处置
// 消费协程不 recover，单条消息的 panic 若放任会终止整个进程
func safe(name string, h Handler) Handler {
	return func(ctx context.Context, body []byte) (err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("queue: 消费者 %s 处理消息 panic: %v", name, r)
				err = fmt.Errorf("consumer %s panicked: %v", name, r)
			}
		}()
		return h(ctx, body)
	}
}
