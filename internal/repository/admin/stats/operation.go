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

// OperationAccumulate 单条消息在指定统计日的各项累加值
type OperationAccumulate struct {
	Count  int
	Paid   int
	Share  int
	Active int
	Amount float64
}

// AccumulateDaily 按业务员与统计日累加运营统计行的各项指标，当日无行则新建
// 与 UpsertDailyActive 保持「每业务员每日一行」的既有语义；日期列为 date 类型，
// 同样按「当日零点 ≤ date < 次日零点」的区间匹配避开跨方言的日期等值比较差异；
// 累加用 COALESCE 兼容指标列为 NULL 的存量行，写法在 MySQL / PostgreSQL 均成立；
// 沿用「先查后写」而不依赖冲突更新，以保证在未建 (channel_id, date) 唯一索引的库上行为一致；
// 已建该唯一索引的库上，并发两消费同时判空会有一侧插入失败，由驱动重试后走上累加分支
func (r *StatsOperationRepository) AccumulateDaily(ctx context.Context, day time.Time, channelID int64, acc OperationAccumulate) error {
	return r.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return accumulateDaily(ctx, tx, day, channelID, acc)
	})
}

// AccumulateDailyTx 在调用方已有的事务上执行累加，供跨表原子业务（如业务员充值结算）复用
// 与 AccumulateDaily 行为完全一致，只是不再自行开事务
func (r *StatsOperationRepository) AccumulateDailyTx(ctx context.Context, tx *gorm.DB, day time.Time, channelID int64, acc OperationAccumulate) error {
	return accumulateDaily(ctx, tx, day, channelID, acc)
}

// accumulateDaily 累加写入的共用实现，tx 为当前事务句柄
func accumulateDaily(ctx context.Context, tx *gorm.DB, day time.Time, channelID int64, acc OperationAccumulate) error {
	next := day.AddDate(0, 0, 1)
	where := "date >= ? AND date < ? AND channel_id = ?"
	args := []any{day, next, channelID}

	count, err := gorm.G[model.StatsOperation](tx).Where(where, args...).Count(ctx, "id")
	if err != nil {
		return fmt.Errorf("query daily operation stats row: %w", err)
	}
	if count == 0 {
		row := model.StatsOperation{
			ChannelID: util.Ptr(channelID),
			Date:      util.Ptr(day),
			Count:     util.Ptr(acc.Count),
			Paid:      util.Ptr(acc.Paid),
			Share:     util.Ptr(acc.Share),
			Active:    util.Ptr(acc.Active),
			Amount:    util.Ptr(acc.Amount),
		}
		if err := gorm.G[model.StatsOperation](tx).Create(ctx, &row); err != nil {
			return fmt.Errorf("create operation stats row: %w", err)
		}
		return nil
	}

	// Generics API 的 Set 按赋值表达式更新（不触发钩子，语义等同 UpdateColumns），
	// 各列累加写成 COALESCE(col, 0) + ?，占位符由 gorm.Expr 携带
	asgs := make([]clause.Assigner, 0, 5)
	for _, col := range []struct {
		name  string
		value any
	}{
		{"count", acc.Count},
		{"paid", acc.Paid},
		{"share", acc.Share},
		{"active", acc.Active},
		{"amount", acc.Amount},
	} {
		asgs = append(asgs, clause.Assignment{
			Column: clause.Column{Name: col.name},
			Value:  gorm.Expr(fmt.Sprintf("COALESCE(%s, 0) + ?", col.name), col.value),
		})
	}
	if _, err := gorm.G[model.StatsOperation](tx).Where(where, args...).Set(asgs...).Update(ctx); err != nil {
		return fmt.Errorf("accumulate operation stats for promoter %d: %w", channelID, err)
	}
	return nil
}

// OperationDailyMetrics 统计重构时可在指定统计日覆盖的运营指标列
// 只含能从业务库溯源的新增人数与充值金额，
// 新增付费 / 新增裂变 / 活跃人数无本地源数据，重构时保留原值不覆盖
type OperationDailyMetrics struct {
	Count  int
	Amount float64
}

// UpsertDailyMetrics 按业务员覆盖指定统计日行的可溯源指标，当日无行则新建
// 与 UpsertDailyActive 保持同一套「先查已有行再分流」写法：
// 已有行按（人数, 金额）取值分组，同值业务员合并为一条更新；无行的业务员整批新建
// 不采取先删后写，以免连带抹掉不可溯源的 paid / share / active 列
func (r *StatsOperationRepository) UpsertDailyMetrics(ctx context.Context, day time.Time, metrics map[int64]OperationDailyMetrics) error {
	if len(metrics) == 0 {
		return nil
	}
	channelIDs := make([]int64, 0, len(metrics))
	for id := range metrics {
		channelIDs = append(channelIDs, id)
	}
	next := day.AddDate(0, 0, 1)

	return r.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		existing, err := gorm.G[model.StatsOperation](tx).
			Where("date >= ? AND date < ? AND channel_id IN ?", day, next, channelIDs).
			Find(ctx)
		if err != nil {
			return fmt.Errorf("query daily operation stats row: %w", err)
		}
		present := make(map[int64]struct{}, len(existing))
		for _, row := range existing {
			if row.ChannelID != nil {
				present[*row.ChannelID] = struct{}{}
			}
		}

		byMetrics := make(map[OperationDailyMetrics][]int64, len(present))
		missing := make([]model.StatsOperation, 0, len(metrics)-len(present))
		for id, m := range metrics {
			if _, ok := present[id]; ok {
				byMetrics[m] = append(byMetrics[m], id)
				continue
			}
			missing = append(missing, model.StatsOperation{
				ChannelID: util.Ptr(id),
				Date:      util.Ptr(day),
				Count:     util.Ptr(m.Count),
				Amount:    util.Ptr(m.Amount),
			})
		}

		for m, ids := range byMetrics {
			if _, err := gorm.G[model.StatsOperation](tx).
				Where("date >= ? AND date < ? AND channel_id IN ?", day, next, ids).
				Set(
					clause.Assignment{Column: clause.Column{Name: "count"}, Value: m.Count},
					clause.Assignment{Column: clause.Column{Name: "amount"}, Value: m.Amount},
				).Update(ctx); err != nil {
				return fmt.Errorf("overwrite operation stats for promoter %v: %w", ids, err)
			}
		}
		if len(missing) > 0 {
			if err := gorm.G[model.StatsOperation](tx).CreateInBatches(ctx, &missing, dailyBatchSize); err != nil {
				return fmt.Errorf("create operation stats row: %w", err)
			}
		}
		return nil
	})
}

// UpsertDailyActive 按业务员更新指定统计日运营统计行的活跃人数（active），当日无行则新建
// 供高频采样反复覆盖同一行，保持「每业务员每日一行」的既有语义
// 日期列为 date 类型，按「当日零点 ≤ date < 次日零点」的区间匹配，避开跨方言的日期等值比较差异
// 表上无 (channel_id, date) 唯一索引，不能依赖冲突更新；MySQL 默认只返回实际改变的行数
// （新旧值相同时为 0），也不能用影响行数判断行是否存在，故先查出当日已有行的业务员再分流写入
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
			return fmt.Errorf("query daily operation stats row: %w", err)
		}
		present := make(map[int64]struct{}, len(existing))
		for _, row := range existing {
			if row.ChannelID != nil {
				present[*row.ChannelID] = struct{}{}
			}
		}

		// 已有行的业务员按活跃人数分组，同值业务员合并为一条更新；无行的业务员整批新建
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
				return fmt.Errorf("update active users for promoter %v: %w", ids, err)
			}
		}
		if len(missing) > 0 {
			if err := gorm.G[model.StatsOperation](tx).CreateInBatches(ctx, &missing, dailyBatchSize); err != nil {
				return fmt.Errorf("create operation stats row: %w", err)
			}
		}
		return nil
	})
}
