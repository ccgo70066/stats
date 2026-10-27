package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// PromotionCompanyService 推广公司服务
type PromotionCompanyService struct {
	service.IService[model.PromotionCompany]
	repo *repoPromotion.PromotionCompanyRepository
}

// NewPromotionCompanyService 创建推广公司服务实例
func NewPromotionCompanyService(repo *repoPromotion.PromotionCompanyRepository) *PromotionCompanyService {
	return &PromotionCompanyService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}
