package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// StatsAgentService 代理统计服务
type StatsAgentService struct {
	service.IService[model.StatsAgent]
}

// NewStatsAgentService 创建代理统计服务实例
func NewStatsAgentService(repo *repoStats.StatsAgentRepository) *StatsAgentService {
	return &StatsAgentService{
		IService: service.NewService(repo),
	}
}
