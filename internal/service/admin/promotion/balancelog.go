package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// PromotionBalancelogService 收益变动服务
type PromotionBalancelogService struct {
	service.IService[model.PromotionBalancelog]
	repo *repoPromotion.PromotionBalancelogRepository
}

// NewPromotionBalancelogService 创建收益变动服务实例
func NewPromotionBalancelogService(repo *repoPromotion.PromotionBalancelogRepository) *PromotionBalancelogService {
	return &PromotionBalancelogService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}
