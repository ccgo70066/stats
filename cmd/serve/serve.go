package serve

import (
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/crontab"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/queue"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/router"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

// NewCommand 返回启动 API 服务的 serve 命令
func NewCommand() *cobra.Command {
	return &cobra.Command{
		Use:           "serve",
		Short:         "启动 API 服务",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          Run,
	}
}

// Run 启动 API 服务
func Run(cmd *cobra.Command, args []string) error {
	// 初始化文件配置系统
	if err := config.Init(); err != nil {
		return fmt.Errorf("initialize config: %w", err)
	}

	// 设置全局时区
	loc, err := time.LoadLocation(config.Get().App.Timezone)
	if err != nil {
		return fmt.Errorf("load timezone: %w", err)
	}
	time.Local = loc

	// 初始化数据库连接
	if err := database.Init(); err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}

	engine := gin.Default()

	// 配置可信代理
	if err := engine.SetTrustedProxies(config.Get().Server.TrustedProxies); err != nil {
		return fmt.Errorf("set trusted proxy: %w", err)
	}

	// 注册跨域中间件
	engine.Use(middleware.CORS())

	// 注册全局接口节流中间件
	engine.Use(middleware.Throttle())

	// 注册数据库中间件
	engine.Use(database.Middleware())

	// 注册路由
	router.Setup(engine)

	// 注册业务定时任务并启动定时任务调度器
	if err := registerCrontabs(); err != nil {
		return fmt.Errorf("register crontab job: %w", err)
	}
	crontab.Manager().Start()
	defer crontab.Manager().Stop()

	// 注册业务队列消费者并启动消费（queue.enabled 关闭时不启动消费）
	if err := registerQueueConsumers(); err != nil {
		return fmt.Errorf("register queue consumer: %w", err)
	}
	queue.Manager().Start()
	defer queue.Manager().Stop()

	cfg := config.Get()
	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	if err := engine.Run(addr); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	return nil
}
