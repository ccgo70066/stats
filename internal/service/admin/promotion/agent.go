package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// PromotionAgentService 推广代理服务
type PromotionAgentService struct {
	service.IService[model.PromotionAgent]
	repo *repoPromotion.PromotionAgentRepository
}

// NewPromotionAgentService 创建推广代理服务实例
func NewPromotionAgentService(repo *repoPromotion.PromotionAgentRepository) *PromotionAgentService {
	return &PromotionAgentService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}
