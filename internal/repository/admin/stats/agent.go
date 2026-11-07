package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// StatsAgentRepository 代理统计仓储
type StatsAgentRepository struct {
	*repository.Repository[model.StatsAgent]
}

// NewStatsAgentRepository 创建代理统计仓储实例
func NewStatsAgentRepository() *StatsAgentRepository {
	return &StatsAgentRepository{
		Repository: repository.NewRepository[model.StatsAgent](),
	}
}
