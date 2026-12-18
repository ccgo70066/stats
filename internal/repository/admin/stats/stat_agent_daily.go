package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// StatAgentDailyRepository 业务库代理每日事实表（aa_stat_agent_daily）只读仓储，
// 供推广后台代理统计页读取；该表的产数与覆写仍由主后台统计任务负责，此处只做查询
type StatAgentDailyRepository struct {
	*repository.Repository[biz.StatAgentDaily]
}

// NewStatAgentDailyRepository 创建代理每日事实表仓储实例（挂业务库连接）
func NewStatAgentDailyRepository() *StatAgentDailyRepository {
	return &StatAgentDailyRepository{
		Repository: repository.NewRepository[biz.StatAgentDaily](
			repository.WithDB(database.ExtraDB(ReportExtraDBName)),
		),
	}
}
