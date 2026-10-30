package stats

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
)

// StatsOperationRepository 运营统计仓储
type StatsOperationRepository struct {
	*repository.Repository[model.StatsOperation]
}

// NewStatsOperationRepository 创建运营统计仓储实例
func NewStatsOperationRepository() *StatsOperationRepository {
	return &StatsOperationRepository{
		Repository: repository.NewRepository[model.StatsOperation](),
	}
}

// UpsertDailyActive 按渠道更新指定统计日运营统计行的活跃人数（active），当日无行则新建
// 供高频采样反复覆盖同一行，保持「每渠道每日一行」的既有语义
// 日期列为 date 类型，按「当日零点 ≤ date < 次日零点」的区间匹配，避开跨方言的日期等值比较差异
// 表上无 (channel_id, date) 唯一索引，不能依赖冲突更新；MySQL 默认只返回实际改变的行数
// （新旧值相同时为 0），也不能用影响行数判断行是否存在，故先查出当日已有行的渠道再分流写入
func (r *StatsOperationRepository) UpsertDailyActive(ctx context.Context, day time.Time, actives map[int64]int) error {
	if len(actives) == 0 {
		return nil
	}
	channelIDs := make([]int64, 0, len(actives))
	for id := range actives {
		channelIDs = append(channelIDs, id)
	}
	next := day.AddDate(0, 0, 1)

	return r.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		existing, err := gorm.G[model.StatsOperation](tx).
			Where("date >= ? AND date < ? AND channel_id IN ?", day, next, channelIDs).
			Find(ctx)
		if err != nil {
			return fmt.Errorf("查询当日运营统计行: %w", err)
		}
		present := make(map[int64]struct{}, len(existing))
		for _, row := range existing {
			if row.ChannelID != nil {
				present[*row.ChannelID] = struct{}{}
			}
		}

		// 已有行的渠道按活跃人数分组，同值渠道合并为一条更新；无行的渠道整批新建
		byActive := make(map[int][]int64, len(present))
		missing := make([]model.StatsOperation, 0, len(actives)-len(present))
		for id, active := range actives {
			if _, ok := present[id]; ok {
				byActive[active] = append(byActive[active], id)
				continue
			}
			// 其余指标留给数据库默认值，由运营侧后续录入
			missing = append(missing, model.StatsOperation{
				ChannelID: util.Ptr(id),
				Date:      util.Ptr(day),
				Active:    util.Ptr(active),
			})
		}

		for active, ids := range byActive {
			if _, err := gorm.G[model.StatsOperation](tx).
				Where("date >= ? AND date < ? AND channel_id IN ?", day, next, ids).
				Update(ctx, "active", active); err != nil {
				return fmt.Errorf("更新渠道 %v 活跃人数: %w", ids, err)
			}
		}
		if len(missing) > 0 {
			if err := gorm.G[model.StatsOperation](tx).CreateInBatches(ctx, &missing, dailyBatchSize); err != nil {
				return fmt.Errorf("新建运营统计行: %w", err)
			}
		}
		return nil
	})
}
