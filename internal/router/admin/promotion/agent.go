package promotion

import (
	handlerPromotion "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/promotion"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		subGroup := group.Group("/promotion/agent")

		repo := repoPromotion.NewPromotionAgentRepository()
		// 业务员服务仅用于复用业务员的数据权限口径（业务部门集合），与代理列表查询无耦合
		channelSvc := svcPromotion.NewPromotionChannelService(repoPromotion.NewPromotionChannelRepository())
		svc := svcPromotion.NewPromotionAgentService(repo, channelSvc)
		h := handlerPromotion.NewPromotionAgentHandler(svc)

		h.RegisterRoutes(subGroup)
	})
}
