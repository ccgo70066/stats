package score

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionScoreLogRepository 积分变动仓储
type PromotionScoreLogRepository struct {
	*repository.Repository[model.PromotionScoreLog]
}

// NewPromotionScoreLogRepository 创建积分变动仓储实例
func NewPromotionScoreLogRepository() *PromotionScoreLogRepository {
	return &PromotionScoreLogRepository{
		Repository: repository.NewRepository[model.PromotionScoreLog](),
	}
}
