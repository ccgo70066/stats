package score

import (
	handlerScore "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/promotion/score"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoScore "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion/score"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcScore "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion/score"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		subGroup := group.Group("/promotion/score/log")

		repo := repoScore.NewPromotionScoreLogRepository()
		svc := svcScore.NewPromotionScoreLogService(repo)
		// 业务员服务仅用于复用业务员的数据权限口径，与本控制器的列表查询无耦合
		channelSvc := svcPromotion.NewPromotionChannelService(repoPromotion.NewPromotionChannelRepository())
		h := handlerScore.NewPromotionScoreLogHandler(svc, channelSvc)

		h.RegisterRoutes(subGroup)
	})
}
