package admin

import (
	"net/http"
	"strconv"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	svcAdmin "github.com/ai-go-hub/ai-go-admin/internal/service/admin"

	"github.com/gin-gonic/gin"
)

// AdminHandler 管理员控制器，嵌入通用控制器并扩展自定义方法
type AdminHandler struct {
	*handler.Handler[model.Admin]
	svc        *svcAdmin.AdminService
	configRepo *repoCommon.ConfigRepository
}

// NewAdminHandler 创建管理员控制器实例
func NewAdminHandler(svc *svcAdmin.AdminService, configRepo *repoCommon.ConfigRepository) *AdminHandler {
	return &AdminHandler{
		Handler:    handler.NewHandler(svc),
		svc:        svc,
		configRepo: configRepo,
	}
}

// GetLoginConfig 返回管理员登录页配置（供前端判断是否启用人机验证码）
func (h *AdminHandler) GetLoginConfig(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	flagType := middleware.FlagNeedLogin
	if admin != nil {
		flagType = middleware.FlagLoggedIn
	}

	httpx.Success(c, httpx.WithData(gin.H{
		"type":    flagType,
		"captcha": config.Get().Captcha.Switches.AdminLogin,
	}))
}

// Login 管理员登录
func (h *AdminHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBind(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	c.Set(middleware.CtxAdminLogTitleKey, "登录")

	result, err := h.svc.Login(c.Request.Context(), &req, httpx.ClientIP(c))
	if err != nil {
		httpx.Fail(c, httpx.WithMessage(err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(result))
}

// LoginConfirm 首次绑定 Google 验证器确认：扫码后提交动态码完成绑定并换取登录令牌
func (h *AdminHandler) LoginConfirm(c *gin.Context) {
	var req dto.LoginConfirmRequest
	if err := c.ShouldBind(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	c.Set(middleware.CtxAdminLogTitleKey, "绑定验证器")

	result, err := h.svc.LoginConfirm(c.Request.Context(), &req, httpx.ClientIP(c))
	if err != nil {
		httpx.Fail(c, httpx.WithMessage(err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(result))
}

// ResetTotp 重置指定管理员的 Google 验证器绑定，仅超级管理员可操作
func (h *AdminHandler) ResetTotp(c *gin.Context) {
	pk := c.Param("pk")
	targetID, err := strconv.ParseUint(pk, 10, 32)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: invalid admin ID"))
		return
	}

	c.Set(middleware.CtxAdminLogTitleKey, "重置验证器")

	if err := h.svc.ResetTotp(c.Request.Context(), middleware.GetAdmin(c), uint(targetID)); err != nil {
		httpx.Fail(c, httpx.WithMessage(err.Error()))
		return
	}

	httpx.Success(c)
}

// Logout 管理员退出登录
func (h *AdminHandler) Logout(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		// 未登录，直接生成成功响应，其意图已自然完成
		// 不能执行任何 token 删除逻辑，因为管理员未认证
		httpx.Success(c)
		return
	}

	c.Set(middleware.CtxAdminLogTitleKey, "注销")

	if err := h.svc.Logout(c.Request.Context(), middleware.GetToken(c)); err != nil {
		httpx.Fail(c)
		return
	}

	httpx.Success(c)
}

// ClearCache 清理后台缓存
//
// 当前后端无可清理的缓存（暂无 Redis/进程内运行时缓存层等）
// 此接口作为契约占位，待后续引入缓存层时在此补充清理逻辑
func (h *AdminHandler) ClearCache(c *gin.Context) {

	c.Set(middleware.CtxAdminLogTitleKey, "清理缓存")

	admin := middleware.GetAdmin(c)
	perm := permission.New()
	super, err := perm.IsSuperAdmin(c, admin.ID)

	if err != nil || !super {
		httpx.Fail(c, httpx.WithCode(http.StatusForbidden), httpx.WithMessage("permission denied"))
		return
	}

	httpx.Success(c)
}

// Init 后台数据初始化接口
func (h *AdminHandler) Init(c *gin.Context) {
	result, err := h.svc.Init(c.Request.Context(), middleware.GetAdmin(c))
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("initialize failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(result))
}

// AIConfig 获取 AI 配置
func (h *AdminHandler) AIConfig(c *gin.Context) {
	cfg, err := h.configRepo.GetConfigsByGroup(c.Request.Context(), "ai")
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("get AI config failed: "+err.Error()))
		return
	}

	configured := true
	if cfg["ai_api_url"] == "" || cfg["ai_api_key"] == "" {
		configured = false
	}

	httpx.Success(c, httpx.WithData(gin.H{
		"configured":    configured,
		"model_list":    cfg["ai_model_list"],
		"default_model": cfg["ai_default_model"],
	}))
}

// RegisterRoutes 注册路由
func (h *AdminHandler) RegisterRoutes(group *gin.RouterGroup) {
	// 只注册自定义路由
	// 不注册基控制器的 CRUD 路由
	group.POST("/login", h.Login)
	group.POST("/login-confirm", h.LoginConfirm)
	group.POST("/logout", middleware.AdminAuthOptional(), h.Logout)
	group.GET("/login-config", middleware.AdminAuthOptional(), h.GetLoginConfig)

	// 重置 Google 验证器绑定：路径与权限节点 auth/admin/reset_2fa 对齐，需登录 + 验权
	group.POST("/auth/admin/reset_2fa/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.ResetTotp)

	group.GET("/init", middleware.AdminAuth(), h.Init)
	group.POST("/clear-cache", middleware.AdminAuth(), h.ClearCache)
	group.GET("/ai-config", middleware.AdminAuth(), h.AIConfig)
}
