package score

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoScore "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion/score"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// PromotionScoreLogService 积分变动服务
type PromotionScoreLogService struct {
	service.IService[model.PromotionScoreLog]
	repo *repoScore.PromotionScoreLogRepository
}

// NewPromotionScoreLogService 创建积分变动服务实例
func NewPromotionScoreLogService(repo *repoScore.PromotionScoreLogRepository) *PromotionScoreLogService {
	return &PromotionScoreLogService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}
