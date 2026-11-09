package api

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcAPI "github.com/ai-go-hub/ai-go-admin/internal/service/api"

	"github.com/gin-gonic/gin"
)

// ChannelHandler 业务员中心控制器：资料 / 收益变动 / 积分变动 / 名下用户充值记录
// 全部只读，数据范围由会话中的业务员身份恒定限定
type ChannelHandler struct {
	svc *svcAPI.ChannelService
}

// NewChannelHandler 创建业务员中心控制器实例
func NewChannelHandler(svc *svcAPI.ChannelService) *ChannelHandler {
	return &ChannelHandler{svc: svc}
}

// RegisterRoutes 注册业务员中心路由（均需登录认证）
func (h *ChannelHandler) RegisterRoutes(group *gin.RouterGroup) {
	authed := group.Group("", middleware.ChannelAuth())
	authed.GET("/user/profile", h.Profile)
	authed.POST("/user/balance_log/list", h.BalanceLogs)
	authed.POST("/user/score_log/list", h.ScoreLogs)
	authed.POST("/user/recharge/list", h.Recharges)
}

// Profile 业务员资料
//
// @Summary       业务员资料
// @Description   当前登录业务员的资料：名称/编码/推广链接/余额/积分/等级/累计收益等，含所属公司与业务部门名称
// @Tags         user
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Success      200   {object}  profileResp  "资料数据；业务员记录不存在时 code=1"
// @Router       /api/user/profile [get]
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

// BalanceLogs 本业务员收益变动记录
//
// @Summary       收益变动记录
// @Description   本业务员的收益变动日志，按 ID 倒序分页；业务员身份取自登录会话，不接受前端指定
// @Tags         user
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Param        body  body      dto.ApiPageRequest   true  "分页参数（page 缺省 1，limit 缺省 10、上限 100）"
// @Success      200   {object}  balanceListResp      "列表数据"
// @Router       /api/user/balance_log/list [post]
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

// ScoreLogs 本业务员积分变动记录
//
// @Summary       积分变动记录
// @Description   本业务员的积分变动日志（充值结算分成、人工调整等），按 ID 倒序分页
// @Tags         user
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Param        body  body      dto.ApiPageRequest   true  "分页参数"
// @Success      200   {object}  scoreListResp        "列表数据"
// @Router       /api/user/score_log/list [post]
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

// Recharges 本业务员名下用户充值记录
//
// @Summary       名下用户充值记录
// @Description   本业务员名下普通用户与主播的充值记录，仅呈现支付成功订单，与后台对账口径一致；按订单创建时间倒序分页
// @Tags         user
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Param        body  body      dto.ApiPageRequest   true  "分页参数"
// @Success      200   {object}  rechargeListResp     "列表数据（数据源为外部业务库，业务员编码缺失时返回空集）"
// @Router       /api/user/recharge/list [post]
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

// requireChannel 取业务员会话，缺失时统一响应未登录并返回 nil（中间件已拦截，此处仅为兜底防御）
func requireChannel(c *gin.Context) *dto.ChannelSession {
	session := middleware.GetChannel(c)
	if session == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return nil
	}
	return session
}

// channelCode 安全取会话中的业务员编码指针
func channelCode(session *dto.ChannelSession) string {
	if session.Code == nil {
		return ""
	}
	return *session.Code
}
