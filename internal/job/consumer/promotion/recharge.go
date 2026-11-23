// Package promotion 推广域的队列消费者声明
package promotion

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue/registry"
	"github.com/ai-go-hub/ai-go-admin/internal/job/consumer/failure"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
)

// RechargeQueue 业务员充值结算队列名，全小写、下划线分隔
const RechargeQueue = "promotion_recharge_settle"

// maxRechargeFailures 同一条消息的连续失败次数上限，达到则丢弃，避免毒消息被驱动无限重投
const maxRechargeFailures = 3

func init() {
	// 只登记构造方式，处理所需依赖留待装配时创建
	registry.Add(registry.Consumer{Name: RechargeQueue, Build: newRechargeSettle})
}

// newRechargeSettle 构造业务员充值结算消费者：
// 消息体为 JSON（业务员编码、日期、新增充值金额、可选代理 ID），收到后在同一事务内累加运营统计与推广统计的当日充值金额，
// 为业务员累计充值流水与经验并按门槛重算等级、按充值前等级赠送比例把收益累加到余额与总收益，
// 并写入收益变动与积分变动日志；消息带 agent_id 时同事务结算代理侧；
// 处理失败交由丢弃器计数，连续失败达到上限时记录日志后丢弃消息
func newRechargeSettle() (registry.Handler, error) {
	settle := svcPromotion.NewRechargeSettle(
		repoStats.NewStatsOperationRepository(),
		repoStats.NewStatsPromotionRepository(),
		repoPromotion.NewPromotionChannelRepository(),
		repoStats.NewStatsAgentRepository(),
	)

	handle := func(ctx context.Context, body []byte) error {
		log.Printf("queue: 收到消息 [%s] %s", RechargeQueue, string(body))

		var msg dto.RechargeSettleMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			return fmt.Errorf("parse promoter recharge settle message %s: %w", string(body), err)
		}
		if err := settle.Settle(ctx, msg); err != nil {
			return fmt.Errorf("settle promoter recharge [%s %s]: %w", msg.ChannelCode, msg.Date, err)
		}
		return nil
	}

	// 包裹连续失败丢弃：返回的处理器在达到上限时返回 nil，驱动据此确认投递即丢弃该消息
	return failure.New(RechargeQueue, maxRechargeFailures).Wrap(handle), nil
}
