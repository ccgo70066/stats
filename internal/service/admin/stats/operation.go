package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// StatsOperationService 运营统计服务
type StatsOperationService struct {
	service.IService[model.StatsOperation]
	repo *repoStats.StatsOperationRepository
}

// NewStatsOperationService 创建运营统计服务实例
func NewStatsOperationService(repo *repoStats.StatsOperationRepository) *StatsOperationService {
	return &StatsOperationService{
		IService: service.NewService(repo),
		repo:     repo,
	}
}
