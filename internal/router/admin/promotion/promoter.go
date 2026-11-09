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
		subGroup := group.Group("/promotion/promoter")

		repo := repoPromotion.NewPromotionPromoterRepository()
		svc := svcPromotion.NewPromotionPromoterService(repo)
		// 业务员服务提供与业务员列表一致的业务部门数据权限口径
		channelSvc := svcPromotion.NewPromotionChannelService(repoPromotion.NewPromotionChannelRepository())
		h := handlerPromotion.NewPromotionPromoterHandler(svc, channelSvc)

		h.RegisterRoutes(subGroup)
	})
}
