package promotion

import (
	handlerPromotion "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/promotion"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcUser "github.com/ai-go-hub/ai-go-admin/internal/service/admin/user"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		subGroup := group.Group("/promotion/promocode")

		// 促销码复用用户服务的数据权限解析（所属用户可见范围与用户列表口径一致）
		userSvc := svcUser.NewService(repoUser.NewUserRepository(), repoUser.NewUserBusinessLogRepository())
		repo := repoPromotion.NewPromocodeRepository()
		svc := svcPromotion.NewPromocodeService(repo, userSvc)
		h := handlerPromotion.NewPromocodeHandler(svc)

		h.RegisterRoutes(subGroup)
	})
}
