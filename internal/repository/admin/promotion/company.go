package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionCompanyRepository 推广公司仓储
type PromotionCompanyRepository struct {
	*repository.Repository[model.PromotionCompany]
}

// NewPromotionCompanyRepository 创建推广公司仓储实例
func NewPromotionCompanyRepository() *PromotionCompanyRepository {
	return &PromotionCompanyRepository{
		Repository: repository.NewRepository[model.PromotionCompany](),
	}
}
