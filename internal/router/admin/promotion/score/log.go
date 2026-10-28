package score

import (
	handlerScore "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/promotion/score"
	repoScore "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion/score"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcScore "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion/score"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		subGroup := group.Group("/promotion/score/log")

		repo := repoScore.NewPromotionScoreLogRepository()
		svc := svcScore.NewPromotionScoreLogService(repo)
		h := handlerScore.NewPromotionScoreLogHandler(svc)

		h.RegisterRoutes(subGroup)
	})
}
