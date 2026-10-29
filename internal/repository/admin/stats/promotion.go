package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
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
