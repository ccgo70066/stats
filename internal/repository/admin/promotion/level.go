package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionLevelRepository 业务员等级仓储
type PromotionLevelRepository struct {
	*repository.Repository[model.PromotionLevel]
}

// NewPromotionLevelRepository 创建业务员等级仓储实例
func NewPromotionLevelRepository() *PromotionLevelRepository {
	return &PromotionLevelRepository{
		Repository: repository.NewRepository[model.PromotionLevel](),
	}
}
