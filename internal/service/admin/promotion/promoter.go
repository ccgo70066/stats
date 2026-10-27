package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// PromotionPromoterService 推广员服务
type PromotionPromoterService struct {
	service.IService[model.PromotionPromoter]
	repo *repoPromotion.PromotionPromoterRepository
}

// NewPromotionPromoterService 创建推广员服务实例
func NewPromotionPromoterService(repo *repoPromotion.PromotionPromoterRepository) *PromotionPromoterService {
	return &PromotionPromoterService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}
