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
		// 推广后台报表直读业务库统计宽表，用户统计类共用一个仓储；业务员服务提供数据权限编码口径
		repo := repoStats.NewStatReportRepository()
		channelSvc := svcPromotion.NewPromotionChannelService(repoPromotion.NewPromotionChannelRepository())

		businessGroup := group.Group("/stats/business")
		handlerStats.NewStatsBusinessHandler(svcStats.NewBusinessReportService(repo), channelSvc).RegisterRoutes(businessGroup)

		userGroup := group.Group("/stats/userreport")
		handlerStats.NewStatsUserReportHandler(svcStats.NewUserReportService(repo), channelSvc).RegisterRoutes(userGroup)

		agentDailyGroup := group.Group("/stats/agentdaily")
		handlerStats.NewStatsAgentDailyHandler(
			svcStats.NewAgentDailyReportService(repoStats.NewStatAgentDailyRepository()),
			channelSvc,
		).RegisterRoutes(agentDailyGroup)
	})
}
