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
		h := handlerPromotion.NewPromotionBalancelogHandler(svc)

		h.RegisterRoutes(subGroup)
	})
}
