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
		subGroup := group.Group("/user")

		repo := repoUser.NewUserRepository()
		logRepo := repoUser.NewUserBusinessLogRepository()
		svc := svcUser.NewService(repo, logRepo)
		h := handlerUser.NewHandler(svc)

		h.RegisterRoutes(subGroup)
	})
}
