package crud

import (
	handlerCrud "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/crud"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	repoAuth "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/auth"
	repoCrud "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/crud"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcCrud "github.com/ai-go-hub/ai-go-admin/internal/service/admin/crud"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		// crud.enabled 关闭时不注册路由，CRUD 记录接口随模块一并关闭
		if !config.Get().CRUD.Enabled {
			return
		}

		repo := repoCrud.NewCrudLogRepository()
		svc := svcCrud.NewCrudLogService(repo, repoAuth.NewAdminRuleRepository())
		h := handlerCrud.NewCrudLogHandler(svc)

		subGroup := group.Group("/crud/log")
		h.RegisterRoutes(subGroup)
	})
}
