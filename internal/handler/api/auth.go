package api

import (
	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcAPI "github.com/ai-go-hub/ai-go-admin/internal/service/api"

	"github.com/gin-gonic/gin"
)

// AuthHandler 渠道端认证控制器（发码 / 登录 / 注销）
type AuthHandler struct {
	svc *svcAPI.AuthService
}

// NewAuthHandler 创建渠道端认证控制器实例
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
