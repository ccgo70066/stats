package stats

import (
	handlerStats "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/stats"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		subGroup := group.Group("/stats/agent")

		repo := repoStats.NewStatsAgentRepository()
		svc := svcStats.NewStatsAgentService(repo)
		h := handlerStats.NewStatsAgentHandler(svc)

		h.RegisterRoutes(subGroup)
	})
}
