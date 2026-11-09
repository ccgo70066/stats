package stats

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"

	"gorm.io/gorm"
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
			return fmt.Errorf("清理统计日旧数据: %w", err)
		}
		if len(rows) == 0 {
			return nil
		}
		if err := gorm.G[model.StatsPromotion](tx).CreateInBatches(ctx, &rows, dailyBatchSize); err != nil {
			return fmt.Errorf("写入推广统计: %w", err)
		}
		return nil
	})
}

// dailyBatchSize 每日统计批量写入的分批大小
const dailyBatchSize = 200
