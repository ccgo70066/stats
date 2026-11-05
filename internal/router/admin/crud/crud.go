package crud

import (
	handlerCrud "github.com/ai-go-hub/ai-go-admin/internal/handler/admin/crud"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	repoAuth "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/auth"
	repoCrud "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/crud"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcCrud "github.com/ai-go-hub/ai-go-admin/internal/service/admin/crud"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.RegisterAdmin(func(group *gin.RouterGroup) {
		// crud.enabled 关闭时不注册路由，整个模块对外不可用
		if !config.Get().CRUD.Enabled {
			return
		}

		svc := svcCrud.NewService(repoCommon.NewConfigRepository())
		h := handlerCrud.NewHandler(svc, repoCrud.NewCrudLogRepository(), repoAuth.NewAdminRuleRepository())

		subGroup := group.Group("/crud")
		h.RegisterRoutes(subGroup)
	})
}
