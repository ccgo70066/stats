package stats

import (
	"context"
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StatsAgentRepository 代理统计仓储
type StatsAgentRepository struct {
	*repository.Repository[model.StatsAgent]
}

// NewStatsAgentRepository 创建代理统计仓储实例
func NewStatsAgentRepository() *StatsAgentRepository {
	return &StatsAgentRepository{
		Repository: repository.NewRepository[model.StatsAgent](),
	}
}

// ReplaceDaily 整批重建指定统计日内给定代理的统计行，供统计全量重构重跑历史天时保持幂等
// 与 StatsPromotionRepository.ReplaceDaily 同构：删除与写入同处一个事务，避免出现「旧行已删、新行未写」的空档；
// 日期列为 date 类型，按「当日零点 ≤ date < 次日零点」的区间匹配避开跨方言的日期等值比较差异
func (r *StatsAgentRepository) ReplaceDaily(ctx context.Context, day time.Time, agentIDs []int64, rows []model.StatsAgent) error {
	return r.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := gorm.G[model.StatsAgent](tx).
			Where("date >= ? AND date < ? AND agent_id IN ?", day, day.AddDate(0, 0, 1), agentIDs).
			Delete(ctx); err != nil {
			return fmt.Errorf("清理代理统计日旧数据: %w", err)
		}
		if len(rows) == 0 {
			return nil
		}
		if err := gorm.G[model.StatsAgent](tx).CreateInBatches(ctx, &rows, dailyBatchSize); err != nil {
			return fmt.Errorf("写入代理统计: %w", err)
		}
		return nil
	})
}

// AccumulateRechargeTx 在调用方已有的事务上按代理与统计日累加当日团队充值（today_recharge），当日无行则新建
// 与 accumulateDaily 保持「先查后写」口径，兼容未建 (agent_id, date) 唯一索引的库；
// 日期列为 date 类型，按「当日零点 ≤ date < 次日零点」的区间匹配避开跨方言的日期等值比较差异；
// 累加用 COALESCE 兼容充值列为 NULL 的存量行，写法在 MySQL / PostgreSQL 均成立
func (r *StatsAgentRepository) AccumulateRechargeTx(ctx context.Context, tx *gorm.DB, day time.Time, agentID int64, amount float64) error {
	next := day.AddDate(0, 0, 1)
	where := "date >= ? AND date < ? AND agent_id = ?"
	args := []any{day, next, agentID}

	count, err := gorm.G[model.StatsAgent](tx).Where(where, args...).Count(ctx, "id")
	if err != nil {
		return fmt.Errorf("查询当日代理统计行: %w", err)
	}
	if count == 0 {
		row := model.StatsAgent{
			AgentID:       util.Ptr(agentID),
			Date:          util.Ptr(day),
			TodayRecharge: util.Ptr(amount),
		}
		if err := gorm.G[model.StatsAgent](tx).Create(ctx, &row); err != nil {
			return fmt.Errorf("新建代理统计行: %w", err)
		}
		return nil
	}

	if _, err := gorm.G[model.StatsAgent](tx).Where(where, args...).Set(
		clause.Assignment{
			Column: clause.Column{Name: "today_recharge"},
			Value:  gorm.Expr("COALESCE(today_recharge, 0) + ?", amount),
		},
	).Update(ctx); err != nil {
		return fmt.Errorf("累加代理 %d 当日充值统计: %w", agentID, err)
	}
	return nil
}
