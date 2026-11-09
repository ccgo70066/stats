package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// PromotionLevelService 业务员等级服务
type PromotionLevelService struct {
	service.IService[model.PromotionLevel]
	repo *repoPromotion.PromotionLevelRepository
}

// NewPromotionLevelService 创建业务员等级服务实例
func NewPromotionLevelService(repo *repoPromotion.PromotionLevelRepository) *PromotionLevelService {
	return &PromotionLevelService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}
