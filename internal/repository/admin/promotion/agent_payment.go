package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionAgentPaymentRepository 代理收款账号仓储
type PromotionAgentPaymentRepository struct {
	*repository.Repository[model.PromotionAgentPayment]
}

// NewPromotionAgentPaymentRepository 创建代理收款账号仓储实例
func NewPromotionAgentPaymentRepository() *PromotionAgentPaymentRepository {
	return &PromotionAgentPaymentRepository{
		Repository: repository.NewRepository[model.PromotionAgentPayment](),
	}
}
