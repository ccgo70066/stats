package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionWithdrawRepository 渠道提现单仓储
type PromotionWithdrawRepository struct {
	*repository.Repository[model.PromotionWithdraw]
}

// NewPromotionWithdrawRepository 创建渠道提现单仓储实例
func NewPromotionWithdrawRepository() *PromotionWithdrawRepository {
	return &PromotionWithdrawRepository{
		Repository: repository.NewRepository[model.PromotionWithdraw](),
	}
}
