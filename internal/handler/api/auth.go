package api

import (
	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcAPI "github.com/ai-go-hub/ai-go-admin/internal/service/api"

	"github.com/gin-gonic/gin"
)

// AuthHandler 代理端认证控制器（三方登录 / 注销）
type AuthHandler struct {
	svc *svcAPI.AuthService
}

// NewAuthHandler 创建代理端认证控制器实例
func NewAuthHandler(svc *svcAPI.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

// RegisterRoutes 注册认证路由：登录公开，注销需登录
func (h *AuthHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/auth/login", h.Login)
	group.POST("/auth/logout", middleware.AgentAuth(), h.Logout)
}

// Login 三方登录，openid 命中绑定代理后签发令牌
//
//	@Summary		三方登录
//	@Description	按 openid 查业务库第三方绑定表取平台用户 ID，命中主库绑定该用户的代理后签发登录令牌，
//	@Description	后续请求携带 Authorization: Bearer <token>；openid_response 为透传参数，暂不校验；
//	@Description	请求头 lang（zh-cn / en）为有效界面语言时，随登录写入代理记录的 lang 字段
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			lang	header	string				false	"界面语言（zh-cn / en），有效时随登录写入代理记录"
//	@Param			body	body		dto.AgentLoginRequest	true	"三方 openid + 透传响应参数"
//	@Success		200		{object}	loginResp				"登录成功；业务失败时 code=1（第三方账号未绑定 / 无登录权限 / 账号已禁用）"
//	@Router			/api/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.AgentLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	resp, err := h.svc.Login(c.Request.Context(), req.OpenID, c.GetHeader("lang"))
	if err != nil {
		httpx.Fail(c, httpx.WithMessage(err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(resp))
}

// Logout 注销当前登录令牌
//
//	@Summary		注销登录
//	@Description	删除当前请求携带的登录令牌
//	@Tags			auth
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string		true	"登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）"	default(Bearer YOUR_TOKEN)
//	@Success		200				{object}	Envelope	"注销成功；业务失败时 code=1"
//	@Failure		401				{object}	Envelope	"未登录或令牌失效（HTTP 200，业务码 401）"
//	@Router			/api/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	session := middleware.GetAgent(c)
	if session == nil {
		httpx.Fail(c, httpx.WithMessage("not logged in"))
		return
	}

	if err := h.svc.Logout(c.Request.Context(), session.Token); err != nil {
		httpx.Fail(c, httpx.WithMessage("logout failed: "+err.Error()))
		return
	}
	httpx.Success(c)
}
