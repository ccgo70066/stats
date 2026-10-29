package stats

import (
	"context"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
)

// StatsPromotionService 推广统计服务
type StatsPromotionService struct {
	service.IService[model.StatsPromotion]
	repo *repoStats.StatsPromotionRepository
}

// NewStatsPromotionService 创建推广统计服务实例
func NewStatsPromotionService(repo *repoStats.StatsPromotionRepository) *StatsPromotionService {
	return &StatsPromotionService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}

// StatsPromotionSummary 推广统计的全量汇总行，字段名与模型列名保持一致供前端合计取值
type StatsPromotionSummary struct {
	TotalAmount       *float64 `json:"total_amount"`
	Amount            *float64 `json:"amount"`
	TodayRecharge     *float64 `json:"today_recharge"`
	YesterdayRecharge *float64 `json:"yesterday_recharge"`
	Count             *int64   `json:"count"`
	TodayCount        *int64   `json:"today_count"`
	YesterdayCount    *int64   `json:"yesterday_count"`
	MonthCount        *int64   `json:"month_count"`
	LastMonthCount    *int64   `json:"last_month_count"`
}

// Summary 按列表同口径的查询条件（含数据权限过滤）对全量数据做聚合，不受分页限制
// 只应用 Where scopes，忽略排序与分页；COALESCE 保证无匹配行时输出 0 而非 NULL
func (s *StatsPromotionService) Summary(ctx context.Context, opts service.Options) (*StatsPromotionSummary, error) {
	// count 是 MySQL 保留字必须加引号，且不可硬编码反引号，由 Dialector 按方言（MySQL 反引号/PG 双引号）引用
	d := s.repo.DB().Dialector
	quote := func(col string) string {
		var b strings.Builder
		d.QuoteTo(&b, col)
		return b.String()
	}

	sumCol := func(field string) string {
		return "COALESCE(SUM(" + quote(field) + "), 0) AS " + quote(field)
	}

	// 服务层的 statement scopes 转为传统 API 所需的 func(*gorm.DB) *gorm.DB，以便 Scan 到聚合结构体
	stmtScopes := make([]func(tx *gorm.DB) *gorm.DB, 0)
	for _, scope := range s.BuildWhereScopes(opts.Wheres) {
		s := scope
		stmtScopes = append(stmtScopes, func(tx *gorm.DB) *gorm.DB { s(tx.Statement); return tx })
	}

	var summary StatsPromotionSummary
	err := s.repo.DB().WithContext(ctx).Model(new(model.StatsPromotion)).
		Scopes(stmtScopes...).
		Select(strings.Join([]string{
			sumCol("total_amount"),
			sumCol("amount"),
			sumCol("today_recharge"),
			sumCol("yesterday_recharge"),
			sumCol("count"),
			sumCol("today_count"),
			sumCol("yesterday_count"),
			sumCol("month_count"),
			sumCol("last_month_count"),
		}, ", ")).
		Scan(&summary).Error
	if err != nil {
		return nil, err
	}
	return &summary, nil
}
