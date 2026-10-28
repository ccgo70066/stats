package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionLevelRepository 渠道等级仓储
type PromotionLevelRepository struct {
	*repository.Repository[model.PromotionLevel]
}

// NewPromotionLevelRepository 创建渠道等级仓储实例
func NewPromotionLevelRepository() *PromotionLevelRepository {
	return &PromotionLevelRepository{
		Repository: repository.NewRepository[model.PromotionLevel](),
	}
}
