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
		subGroup := group.Group("/user/recharge")

		// 充值记录复用用户服务的数据权限解析（可见业务员口径与用户列表一致）
		userSvc := svcUser.NewService(repoUser.NewUserRepository(), repoUser.NewUserBusinessLogRepository())
		repo := repoUser.NewRechargeRepository()
		svc := svcUser.NewRechargeService(repo, userSvc)
		h := handlerUser.NewRechargeHandler(svc)

		h.RegisterRoutes(subGroup)
	})
}
