package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionChannelPaymentRepository 渠道收款账号仓储
type PromotionChannelPaymentRepository struct {
	*repository.Repository[model.PromotionChannelPayment]
}

// NewPromotionChannelPaymentRepository 创建渠道收款账号仓储实例
func NewPromotionChannelPaymentRepository() *PromotionChannelPaymentRepository {
	return &PromotionChannelPaymentRepository{
		Repository: repository.NewRepository[model.PromotionChannelPayment](),
	}
}
