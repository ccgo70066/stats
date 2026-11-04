package router

import (
	// 空白导入触发子目录 init() 自动注册路由
	_ "github.com/ai-go-hub/ai-go-admin/docs" // swag init 生成的渠道端 Swagger 规格（注册 swagger 模板）
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/admin"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/admin/auth"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/admin/crud"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/admin/promotion"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/admin/promotion/score"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/admin/routine"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/admin/stats"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/admin/user"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/api"
	_ "github.com/ai-go-hub/ai-go-admin/internal/router/common"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"

	"github.com/swaggo/files"
	githubSwagger "github.com/swaggo/gin-swagger"

	"github.com/gin-gonic/gin"
)

// Setup 遍历所有已注册的路由模块，传入 Engine 完成注册
func Setup(r *gin.Engine) {
	// 渠道端 Swagger 文档：仅非 release 模式挂载，生产不暴露文档入口
	if gin.Mode() != gin.ReleaseMode {
		r.GET("/swagger/*any", githubSwagger.WrapHandler(swaggerFiles.Handler))
	}

	for _, fn := range registry.Routes {
		fn(r)
	}

	// 后台路由分组
	adminGroup := r.Group(config.Get().Server.AdminBaseRoutePath)

	// 注册管理员操作日志中间件
	adminGroup.Use(middleware.AdminLog())

	// 注册全部后台路由
	for _, fn := range registry.AdminRoutes {
		fn(adminGroup)
	}
}
