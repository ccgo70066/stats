package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionAgentBalancelogRepository 代理收益变动仓储
type PromotionAgentBalancelogRepository struct {
	*repository.Repository[model.PromotionAgentBalancelog]
}

// NewPromotionAgentBalancelogRepository 创建代理收益变动仓储实例
func NewPromotionAgentBalancelogRepository() *PromotionAgentBalancelogRepository {
	return &PromotionAgentBalancelogRepository{
		Repository: repository.NewRepository[model.PromotionAgentBalancelog](),
	}
}
