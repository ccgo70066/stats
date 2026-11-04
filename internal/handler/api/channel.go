package api

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcAPI "github.com/ai-go-hub/ai-go-admin/internal/service/api"

	"github.com/gin-gonic/gin"
)

// ChannelHandler 渠道中心控制器：资料 / 收益变动 / 积分变动 / 名下用户充值记录
// 全部只读，数据范围由会话中的渠道身份恒定限定
type ChannelHandler struct {
	svc *svcAPI.ChannelService
}

// NewChannelHandler 创建渠道中心控制器实例
func NewChannelHandler(svc *svcAPI.ChannelService) *ChannelHandler {
	return &ChannelHandler{svc: svc}
}

// RegisterRoutes 注册渠道中心路由（均需登录认证）
func (h *ChannelHandler) RegisterRoutes(group *gin.RouterGroup) {
	authed := group.Group("", middleware.ChannelAuth())
	authed.GET("/user/profile", h.Profile)
	authed.POST("/user/balance_log/list", h.BalanceLogs)
	authed.POST("/user/score_log/list", h.ScoreLogs)
	authed.POST("/user/recharge/list", h.Recharges)
}

// Profile 渠道资料
func (h *ChannelHandler) Profile(c *gin.Context) {
	session := requireChannel(c)
	if session == nil {
		return
	}

	profile, err := h.svc.Profile(c.Request.Context(), session.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(profile))
}

// BalanceLogs 本渠道收益变动记录
func (h *ChannelHandler) BalanceLogs(c *gin.Context) {
	session := requireChannel(c)
	if session == nil {
		return
	}

	var req dto.ApiPageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	list, total, err := h.svc.BalanceLogs(c.Request.Context(), session.ID, req.Page, req.Limit)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": list, "total": total}))
}

// ScoreLogs 本渠道积分变动记录
func (h *ChannelHandler) ScoreLogs(c *gin.Context) {
	session := requireChannel(c)
	if session == nil {
		return
	}

	var req dto.ApiPageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	list, total, err := h.svc.ScoreLogs(c.Request.Context(), session.ID, req.Page, req.Limit)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": list, "total": total}))
}

// Recharges 本渠道名下用户充值记录
func (h *ChannelHandler) Recharges(c *gin.Context) {
	session := requireChannel(c)
	if session == nil {
		return
	}

	var req dto.ApiPageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	list, total, err := h.svc.Recharges(c.Request.Context(), channelCode(session), req.Page, req.Limit)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": list, "total": total}))
}

// requireChannel 取渠道会话，缺失时统一响应未登录并返回 nil（中间件已拦截，此处仅为兜底防御）
func requireChannel(c *gin.Context) *dto.ChannelSession {
	session := middleware.GetChannel(c)
	if session == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return nil
	}
	return session
}

// channelCode 安全取会话中的渠道编码指针
func channelCode(session *dto.ChannelSession) string {
	if session.Code == nil {
		return ""
	}
	return *session.Code
}
