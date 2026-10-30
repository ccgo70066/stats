package stats

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"

	"gorm.io/gorm"
)

// OperationAccumulate 运营统计累加：消费外部投递的渠道指标增量，累加写入运营统计表
// 消息以渠道编码（渠道号）标识渠道，先解析为主库渠道 ID 再定位「每渠道每日一行」的统计行
type OperationAccumulate struct {
	repo *repoStats.StatsOperationRepository
}

// NewOperationAccumulate 创建运营统计累加实例
// 仓储由调用方注入以保持分层依赖方向
func NewOperationAccumulate(repo *repoStats.StatsOperationRepository) *OperationAccumulate {
	return &OperationAccumulate{repo: repo}
}

// Handle 处理一条累加消息：解析渠道与日期后按列累加，当日无行则新建
// 渠道编码未匹配到渠道、日期非法均返回错误，交由队列驱动重试（redis 重新入队 / amqp nack requeue）
func (a *OperationAccumulate) Handle(ctx context.Context, msg dto.OperationAccumulateMessage) error {
	code := strings.TrimSpace(msg.ChannelCode)
	if code == "" {
		return fmt.Errorf("渠道号为空")
	}
	channel, err := gorm.G[model.PromotionChannel](database.DB().WithContext(ctx)).
		Where("code = ?", code).First(ctx)
	if err != nil {
		return fmt.Errorf("按渠道号 %q 查询推广渠道: %w", code, err)
	}

	day, err := ParseStatDate(msg.Date)
	if err != nil {
		return err
	}

	return a.repo.AccumulateDaily(ctx, day, int64(channel.ID), repoStats.OperationAccumulate{
		Count:  msg.Count,
		Paid:   msg.Paid,
		Share:  msg.Share,
		Active: msg.Active,
		Amount: msg.Amount,
	})
}

// ParseStatDate 解析消息中的统计日期，归一到当日零点，供渠道充值结算等消费服务复用
// 兼容纯日期与带时间的写法（如投递端把时间戳序列化成 2006-01-02 15:04:05），统一取日期部分；
// 按进程本地时区解析，与在线采样、每日统计的 dayStart(time.Now()) 口径保持一致，
// 避免同一统计日因时区偏移落到不同区间而写坏「每渠道每日一行」
func ParseStatDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("统计日期为空")
	}
	if i := strings.IndexAny(s, " tT"); i > 0 {
		s = s[:i]
	}
	t, err := time.ParseInLocation(time.DateOnly, s, time.Local)
	if err != nil {
		return time.Time{}, fmt.Errorf("解析统计日期 %q: %w", s, err)
	}
	return dayStart(t), nil
}
