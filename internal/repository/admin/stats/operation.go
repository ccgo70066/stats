package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// StatsOperationRepository 运营统计仓储
type StatsOperationRepository struct {
	*repository.Repository[model.StatsOperation]
}

// NewStatsOperationRepository 创建运营统计仓储实例
func NewStatsOperationRepository() *StatsOperationRepository {
	return &StatsOperationRepository{
		Repository: repository.NewRepository[model.StatsOperation](),
	}
}
