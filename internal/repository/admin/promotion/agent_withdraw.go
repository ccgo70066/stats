package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionAgentWithdrawRepository 代理收益提现单仓储
type PromotionAgentWithdrawRepository struct {
	*repository.Repository[model.PromotionAgentWithdraw]
}

// NewPromotionAgentWithdrawRepository 创建代理收益提现单仓储实例
func NewPromotionAgentWithdrawRepository() *PromotionAgentWithdrawRepository {
	return &PromotionAgentWithdrawRepository{
		Repository: repository.NewRepository[model.PromotionAgentWithdraw](),
	}
}
