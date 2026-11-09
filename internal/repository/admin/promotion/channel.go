package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionChannelRepository 业务员仓储
type PromotionChannelRepository struct {
	*repository.Repository[model.PromotionChannel]
}

// NewPromotionChannelRepository 创建业务员仓储实例
func NewPromotionChannelRepository() *PromotionChannelRepository {
	return &PromotionChannelRepository{
		Repository: repository.NewRepository[model.PromotionChannel](),
	}
}
