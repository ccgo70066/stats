package stats

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// OperationAccumulate 运营统计累加：消费外部投递的业务员指标增量，累加写入运营统计表
// 消息以业务员编码（业务员编码）标识业务员，先解析为主库业务员 ID 再定位「每业务员每日一行」的统计行
type OperationAccumulate struct {
	repo *repoStats.StatsOperationRepository
}

// NewOperationAccumulate 创建运营统计累加实例
// 仓储由调用方注入以保持分层依赖方向
func NewOperationAccumulate(repo *repoStats.StatsOperationRepository) *OperationAccumulate {
	return &OperationAccumulate{repo: repo}
}

// Handle 处理一条累加消息：解析业务员与日期后按列累加，当日无行则新建；
// 消息含新增人数时同步累加业务员表的累计人数（total_count），且 agent_id 非 0 时同口径累加代理表累计人数，
// 多处写库在同一事务内完成，避免错账
// 业务员编码未匹配到业务员、日期非法均返回错误，交由队列驱动重试（redis 重新入队 / amqp nack requeue）
func (a *OperationAccumulate) Handle(ctx context.Context, msg dto.OperationAccumulateMessage) error {
	code := strings.TrimSpace(msg.ChannelCode)
	if code == "" {
		return fmt.Errorf("promoter code is empty")
	}
	channel, err := gorm.G[model.PromotionChannel](a.repo.DB().WithContext(ctx)).
		Where("code = ?", code).First(ctx)
	if err != nil {
		return fmt.Errorf("query promoter by code %q: %w", code, err)
	}

	day, err := ParseStatDate(msg.Date)
	if err != nil {
		return err
	}

	acc := repoStats.OperationAccumulate{
		Count:  msg.Count,
		Paid:   msg.Paid,
		Share:  msg.Share,
		Active: msg.Active,
		Amount: msg.Amount,
	}
	return a.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := a.repo.AccumulateDailyTx(ctx, tx, day, int64(channel.ID), acc); err != nil {
			return err
		}
		// total_count 为纯累加表达式，不依赖先读后写，天然免疫并发读改写错位；
		// COALESCE 兼容存量 NULL 行，写法在 MySQL / PostgreSQL 均成立
		if msg.Count != 0 {
			asgs := []clause.Assigner{
				clause.Assignment{
					Column: clause.Column{Name: "total_count"},
					Value:  gorm.Expr("COALESCE(total_count, 0) + ?", msg.Count),
				},
			}
			if _, err := gorm.G[model.PromotionChannel](tx).Where("id = ?", channel.ID).Set(asgs...).Update(ctx); err != nil {
				return fmt.Errorf("accumulate total users for promoter %d: %w", channel.ID, err)
			}
			// agent_id 非 0 且含新增人数时，同口径累加代理表累计人数；
			if msg.AgentID != 0 {
				if _, err := gorm.G[model.PromotionAgent](tx).Where("id = ?", msg.AgentID).Set(asgs...).Update(ctx); err != nil {
					return fmt.Errorf("accumulate total users for agent %d: %w", msg.AgentID, err)
				}
			}
		}
		return nil
	})
}

// ParseStatDate 解析消息中的统计日期，归一到当日零点，供业务员充值结算等消费服务复用
// 兼容纯日期与带时间的写法（如投递端把时间戳序列化成 2006-01-02 15:04:05），统一取日期部分；
// 按进程本地时区解析，与在线采样、每日统计的 dayStart(time.Now()) 口径保持一致，
// 避免同一统计日因时区偏移落到不同区间而写坏「每业务员每日一行」
func ParseStatDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("stats date is empty")
	}
	if i := strings.IndexAny(s, " tT"); i > 0 {
		s = s[:i]
	}
	t, err := time.ParseInLocation(time.DateOnly, s, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse stats date %q: %w", s, err)
	}
	return dayStart(t), nil
}
