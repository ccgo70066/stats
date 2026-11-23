// Package stats 运营统计域的队列消费者声明
package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/registry"
	"github.com/ai-go-hub/ai-go-admin/internal/job/consumer/failure"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"
)

// operationQueue 运营统计累加队列名，全小写、下划线分隔
const operationQueue = "stats_operation_accumulate"

// maxOperationFailures 同一条消息的连续失败次数上限，达到则丢弃，避免毒消息被驱动无限重投
const maxOperationFailures = 3

func init() {
	// 只登记构造方式，处理所需依赖留待装配时创建
	registry.Add(registry.Consumer{Name: operationQueue, Build: newOperationAccumulate})
}

// newOperationAccumulate 构造运营统计累加消费者：
// 消息体为 JSON（业务员编码、日期、新增人数、新增付费、新增裂变、新增活跃用户、新增充值金额），
// 收到后按「业务员编码 + 日期」定位运营统计行并累加各项指标，当日无行则新建；
// 处理失败交由丢弃器计数，连续失败达到上限时记录日志后丢弃消息
func newOperationAccumulate() (registry.Handler, error) {
	accumulate := svcStats.NewOperationAccumulate(repoStats.NewStatsOperationRepository())

	handle := func(ctx context.Context, body []byte) error {
		log.Printf("queue: 收到消息 [%s] %s", operationQueue, string(body))

		var msg dto.OperationAccumulateMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			return fmt.Errorf("parse operation accumulate message %s: %w", string(body), err)
		}
		if err := accumulate.Handle(ctx, msg); err != nil {
			return fmt.Errorf("accumulate operation stats [%s %s]: %w", msg.ChannelCode, msg.Date, err)
		}
		return nil
	}

	// 包裹连续失败丢弃：返回的处理器在达到上限时返回 nil，驱动据此确认投递即丢弃该消息
	return failure.New(operationQueue, maxOperationFailures).Wrap(handle), nil
}
