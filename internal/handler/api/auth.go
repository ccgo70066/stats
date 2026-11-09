package api

import (
	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcAPI "github.com/ai-go-hub/ai-go-admin/internal/service/api"

	"github.com/gin-gonic/gin"
)

// AuthHandler 业务员端认证控制器（发码 / 登录 / 注销）
type AuthHandler struct {
	svc *svcAPI.AuthService
}

// NewAuthHandler 创建业务员端认证控制器实例
func NewAuthHandler(svc *svcAPI.AuthService) *AuthHandler {
	return &AuthHandler{svc: svc}
}

// RegisterRoutes 注册认证路由：发码与登录公开，注销需登录
func (h *AuthHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/auth/send_code", h.SendCode)
	group.POST("/auth/login", h.Login)
	group.POST("/auth/logout", middleware.ChannelAuth(), h.Logout)
}

// SendCode 发送登录邮箱验证码
//
// @Summary       发送登录邮箱验证码
// @Description   校验业务员登录邮箱后，向该邮箱下发 6 位数字验证码（有效期 10 分钟，同账号 60 秒重发冷却）
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      dto.ChannelSendCodeRequest  true  "登录邮箱"
// @Success      200   {object}  Envelope                    "发送成功；业务失败时 code=1，message 为原因（账号不存在/禁用/冷却中/邮件未配置）"
// @Router       /api/auth/send_code [post]
func (h *AuthHandler) SendCode(c *gin.Context) {
	var req dto.ChannelSendCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	if err := h.svc.SendEmailCode(c.Request.Context(), req.Username); err != nil {
		httpx.Fail(c, httpx.WithMessage(err.Error()))
		return
	}
	httpx.Success(c, httpx.WithMessage("验证码已发送至登录邮箱"))
}

// Login 邮箱验证码登录，成功后返回令牌
//
// @Summary       邮箱验证码登录
// @Description   校验验证码（一次性消费）后签发业务员登录令牌，后续请求携带 Authorization: Bearer <token>
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      dto.ChannelLoginRequest  true  "登录邮箱 + 6 位验证码"
// @Success      200   {object}  loginResp                "登录成功；业务失败时 code=1（验证码错误/失效、账号不存在或禁用）"
// @Router       /api/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.ChannelLoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	resp, err := h.svc.Login(c.Request.Context(), req.Username, req.Code)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage(err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(resp))
}

// Logout 注销当前登录令牌
//
// @Summary       注销登录
// @Description   删除当前请求携带的登录令牌
// @Tags         auth
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Success      200   {object}  Envelope  "注销成功；业务失败时 code=1"
// @Failure      401   {object}  Envelope  "未登录或令牌失效（HTTP 200，业务码 401）"
// @Router       /api/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	session := middleware.GetChannel(c)
	if session == nil {
		httpx.Fail(c, httpx.WithMessage("未登录"))
		return
	}

	if err := h.svc.Logout(c.Request.Context(), session.Token); err != nil {
		httpx.Fail(c, httpx.WithMessage("注销失败: "+err.Error()))
		return
	}
	httpx.Success(c)
}
