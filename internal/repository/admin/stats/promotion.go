package stats

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StatsPromotionRepository 推广统计仓储
type StatsPromotionRepository struct {
	*repository.Repository[model.StatsPromotion]
}

// NewStatsPromotionRepository 创建推广统计仓储实例
func NewStatsPromotionRepository() *StatsPromotionRepository {
	return &StatsPromotionRepository{
		Repository: repository.NewRepository[model.StatsPromotion](),
	}
}

// ReplaceDaily 整批重建指定统计日内给定业务员的统计行，用于定时任务重跑时保持幂等
// 删除与写入同处一个事务，避免出现「旧行已删、新行未写」的空档
// 日期列为 date 类型，按「当日零点 ≤ date < 次日零点」的区间匹配，避开跨方言的日期等值比较差异
func (r *StatsPromotionRepository) ReplaceDaily(ctx context.Context, day time.Time, channelIDs []int64, rows []model.StatsPromotion) error {
	return r.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := gorm.G[model.StatsPromotion](tx).
			Where("date >= ? AND date < ? AND channel_id IN ?", day, day.AddDate(0, 0, 1), channelIDs).
			Delete(ctx); err != nil {
			return fmt.Errorf("clean old stats data: %w", err)
		}
		if len(rows) == 0 {
			return nil
		}
		if err := gorm.G[model.StatsPromotion](tx).CreateInBatches(ctx, &rows, dailyBatchSize); err != nil {
			return fmt.Errorf("write promotion stats: %w", err)
		}
		return nil
	})
}

// AccumulateRechargeTx 在调用方已有的事务上按业务员与统计日累加当日团队充值（today_recharge），当日无行则新建
// 与 StatsAgentRepository.AccumulateRechargeTx 同构，保持「先查后写」口径，兼容未建 (channel_id, date) 唯一索引的库；
// 日期列为 date 类型，按「当日零点 ≤ date < 次日零点」的区间匹配避开跨方言的日期等值比较差异；
// 累加用 COALESCE 兼容充值列为 NULL 的存量行，写法在 MySQL / PostgreSQL 均成立；
// 新建行只填当日充值，其余统计列留给每日定时任务按业务库全量口径重建
func (r *StatsPromotionRepository) AccumulateRechargeTx(ctx context.Context, tx *gorm.DB, day time.Time, channelID int64, amount float64) error {
	next := day.AddDate(0, 0, 1)
	where := "date >= ? AND date < ? AND channel_id = ?"
	args := []any{day, next, channelID}

	count, err := gorm.G[model.StatsPromotion](tx).Where(where, args...).Count(ctx, "id")
	if err != nil {
		return fmt.Errorf("query daily promotion stats row: %w", err)
	}
	if count == 0 {
		row := model.StatsPromotion{
			ChannelID:     new(channelID),
			Date:          new(day),
			TodayRecharge: new(amount),
		}
		if err := gorm.G[model.StatsPromotion](tx).Create(ctx, &row); err != nil {
			return fmt.Errorf("create promotion stats row: %w", err)
		}
		return nil
	}

	if _, err := gorm.G[model.StatsPromotion](tx).Where(where, args...).Set(
		clause.Assignment{
			Column: clause.Column{Name: "today_recharge"},
			Value:  gorm.Expr("COALESCE(today_recharge, 0) + ?", amount),
		},
	).Update(ctx); err != nil {
		return fmt.Errorf("accumulate daily recharge stats for promoter %d: %w", channelID, err)
	}
	return nil
}

// dailyBatchSize 每日统计批量写入的分批大小
const dailyBatchSize = 200
