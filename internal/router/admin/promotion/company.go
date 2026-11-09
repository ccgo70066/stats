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
		subGroup := group.Group("/promotion/company")

		repo := repoPromotion.NewPromotionCompanyRepository()
		svc := svcPromotion.NewPromotionCompanyService(repo)
		// 业务员服务提供与公司列表数据权限口径（沿绑定公司与可见业务部门推导）
		channelSvc := svcPromotion.NewPromotionChannelService(repoPromotion.NewPromotionChannelRepository())
		h := handlerPromotion.NewPromotionCompanyHandler(svc, channelSvc)

		h.RegisterRoutes(subGroup)
	})
}
