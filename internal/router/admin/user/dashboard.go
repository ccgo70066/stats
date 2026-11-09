package user

import (
	handlerUser "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/user"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcUser "github.com/ai-go-hub/ai-go-admin/internal/service/admin/user"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		subGroup := group.Group("/user/dashboard")

		// 控制台 KPI 复用用户服务的数据权限解析（可见业务员口径与用户 / 充值记录列表一致）
		userRepo := repoUser.NewUserRepository()
		userSvc := svcUser.NewService(userRepo, repoUser.NewUserBusinessLogRepository())
		svc := svcUser.NewDashboardService(userSvc, userRepo, repoUser.NewRechargeRepository())
		h := handlerUser.NewDashboardHandler(svc)

		h.RegisterRoutes(subGroup)
	})
}
