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
		subGroup := group.Group("/promotion/balancelog")

		repo := repoPromotion.NewPromotionBalancelogRepository()
		svc := svcPromotion.NewPromotionBalancelogService(repo)
		// 业务员服务仅用于复用业务员的数据权限口径，与本控制器的列表查询无耦合
		channelSvc := svcPromotion.NewPromotionChannelService(repoPromotion.NewPromotionChannelRepository())
		h := handlerPromotion.NewPromotionBalancelogHandler(svc, channelSvc)

		h.RegisterRoutes(subGroup)
	})
}
