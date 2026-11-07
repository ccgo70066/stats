package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionAgentRepository 推广代理仓储
type PromotionAgentRepository struct {
	*repository.Repository[model.PromotionAgent]
}

// NewPromotionAgentRepository 创建推广代理仓储实例
func NewPromotionAgentRepository() *PromotionAgentRepository {
	return &PromotionAgentRepository{
		Repository: repository.NewRepository[model.PromotionAgent](),
	}
}
