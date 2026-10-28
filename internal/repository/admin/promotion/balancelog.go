package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionBalancelogRepository 收益变动仓储
type PromotionBalancelogRepository struct {
	*repository.Repository[model.PromotionBalancelog]
}

// NewPromotionBalancelogRepository 创建收益变动仓储实例
func NewPromotionBalancelogRepository() *PromotionBalancelogRepository {
	return &PromotionBalancelogRepository{
		Repository: repository.NewRepository[model.PromotionBalancelog](),
	}
}
