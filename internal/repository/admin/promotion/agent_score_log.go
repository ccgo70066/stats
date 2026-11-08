package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// PromotionAgentScoreLogRepository 代理积分变动仓储
type PromotionAgentScoreLogRepository struct {
	*repository.Repository[model.PromotionAgentScoreLog]
}

// NewPromotionAgentScoreLogRepository 创建代理积分变动仓储实例
func NewPromotionAgentScoreLogRepository() *PromotionAgentScoreLogRepository {
	return &PromotionAgentScoreLogRepository{
		Repository: repository.NewRepository[model.PromotionAgentScoreLog](),
	}
}
