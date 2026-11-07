package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/gin-gonic/gin"
)

// StatsAgentHandler 代理统计控制器
type StatsAgentHandler struct {
	*handler.Handler[model.StatsAgent]
}

// NewStatsAgentHandler 创建代理统计控制器实例
// 代理自身不挂公司 / 业务员（与推广代理列表口径一致），故统计仅按代理维度展示，不下发数据权限过滤
func NewStatsAgentHandler(svc *svcStats.StatsAgentService) *StatsAgentHandler {
	h := &StatsAgentHandler{}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionAgent"},
		}))
	return h
}

// RegisterRoutes 注册路由（仅列表，不提供添加 / 编辑 / 删除）
func (h *StatsAgentHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
}
