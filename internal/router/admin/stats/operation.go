package stats

import (
	handlerStats "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/stats"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		subGroup := group.Group("/stats/operation")

		repo := repoStats.NewStatsOperationRepository()
		svc := svcStats.NewStatsOperationService(repo)
		// 业务员服务提供与业务员列表一致的数据权限口径
		channelSvc := svcPromotion.NewPromotionChannelService(repoPromotion.NewPromotionChannelRepository())
		h := handlerStats.NewStatsOperationHandler(svc, channelSvc)

		h.RegisterRoutes(subGroup)
	})
}
