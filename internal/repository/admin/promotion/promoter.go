package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionPromoterRepository 推广专员仓储
type PromotionPromoterRepository struct {
	*repository.Repository[model.PromotionPromoter]
}

// NewPromotionPromoterRepository 创建推广专员仓储实例
func NewPromotionPromoterRepository() *PromotionPromoterRepository {
	return &PromotionPromoterRepository{
		Repository: repository.NewRepository[model.PromotionPromoter](),
	}
}
