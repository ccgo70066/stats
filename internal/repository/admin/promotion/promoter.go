package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionPromoterRepository 业务部门仓储
type PromotionPromoterRepository struct {
	*repository.Repository[model.PromotionPromoter]
}

// NewPromotionPromoterRepository 创建业务部门仓储实例
func NewPromotionPromoterRepository() *PromotionPromoterRepository {
	return &PromotionPromoterRepository{
		Repository: repository.NewRepository[model.PromotionPromoter](),
	}
}
