package api

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/i18n"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcAPI "github.com/ai-go-hub/ai-go-admin/internal/service/api"

	"github.com/gin-gonic/gin"
)

// AgentHandler 代理中心控制器：资料 / 收益变动 / 积分变动 / 名下用户充值记录
// 全部只读，数据范围由会话中的代理身份恒定限定
type AgentHandler struct {
	svc *svcAPI.AgentService
}

// NewAgentHandler 创建代理中心控制器实例
func NewAgentHandler(svc *svcAPI.AgentService) *AgentHandler {
	return &AgentHandler{svc: svc}
}

// RegisterRoutes 注册代理中心路由（均需登录认证）
func (h *AgentHandler) RegisterRoutes(group *gin.RouterGroup) {
	authed := group.Group("", middleware.AgentAuth())
	authed.GET("/user/stats", h.Stats)
	authed.GET("/user/profile", h.Profile)
	authed.POST("/user/switch_lang", h.SwitchLang)
	authed.POST("/user/balance_log/list", h.BalanceLogs)
	authed.POST("/user/score_log/list", h.ScoreLogs)
	authed.POST("/user/recharge/list", h.Recharges)
}

// Stats 代理统计概览
//
//	@Summary		代理统计
//	@Description	当前登录代理的统计概览：今日 / 昨日新增用户数（按加入时间）、名下总用户数、总收益、总提现（已到账）、在途提现（待审核 / 到账异常 / 处理中）、当前可提现余额、当前代理等级、配置表 amount_rate 的值
//	@Tags			user
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string		true	"登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）"	default(Bearer YOUR_TOKEN)
//	@Success		200				{object}	statsResp	"统计数据；查询失败时 code=1"
//	@Router			/api/user/stats [get]
func (h *AgentHandler) Stats(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	stats, err := h.svc.Stats(c.Request.Context(), session.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyQueryFailed, err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(stats))
}

// Profile 代理资料
//
//	@Summary		代理资料
//	@Description	当前登录代理的资料：编码/所属业务员/推广链接/余额/积分/等级/累计收益等，含所属公司与业务部门名称
//	@Tags			user
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string		true	"登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）"	default(Bearer YOUR_TOKEN)
//	@Success		200				{object}	profileResp	"资料数据；代理记录不存在时 code=1"
//	@Router			/api/user/profile [get]
func (h *AgentHandler) Profile(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	profile, err := h.svc.Profile(c.Request.Context(), session.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyQueryFailed, err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(profile))
}

// BalanceLogs 本代理收益变动记录
//
//	@Summary		收益变动记录
//	@Description	本代理的收益变动日志，按 ID 倒序分页；代理身份取自登录会话，不接受前端指定
//	@Tags			user
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string				true	"登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）"	default(Bearer YOUR_TOKEN)
//	@Param			body			body		dto.ApiPageRequest	true	"分页参数（page 缺省 1，limit 缺省 10、上限 100）"
//	@Success		200				{object}	balanceListResp		"列表数据"
//	@Router			/api/user/balance_log/list [post]
func (h *AgentHandler) BalanceLogs(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	var req dto.ApiPageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyInvalidParameters, err.Error()))
		return
	}

	list, total, err := h.svc.BalanceLogs(c.Request.Context(), session.ID, req.Page, req.Limit)
	if err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyQueryFailed, err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": list, "total": total}))
}

// ScoreLogs 本代理积分变动记录
//
//	@Summary		积分变动记录
//	@Description	本代理的积分变动日志（充值结算分成、人工调整等），按 ID 倒序分页
//	@Tags			user
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string				true	"登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）"	default(Bearer YOUR_TOKEN)
//	@Param			body			body		dto.ApiPageRequest	true	"分页参数"
//	@Success		200				{object}	scoreListResp		"列表数据"
//	@Router			/api/user/score_log/list [post]
func (h *AgentHandler) ScoreLogs(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	var req dto.ApiPageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyInvalidParameters, err.Error()))
		return
	}

	list, total, err := h.svc.ScoreLogs(c.Request.Context(), session.ID, req.Page, req.Limit)
	if err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyQueryFailed, err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": list, "total": total}))
}

// Recharges 本代理名下用户充值记录
//
//	@Summary		名下用户充值记录
//	@Description	本代理名下普通用户与主播的充值记录，仅呈现支付成功订单，与后台对账口径一致；按订单创建时间倒序分页
//	@Tags			user
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string				true	"登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）"	default(Bearer YOUR_TOKEN)
//	@Param			body			body		dto.ApiPageRequest	true	"分页参数"
//	@Success		200				{object}	rechargeListResp	"列表数据（数据源为外部业务库）"
//	@Router			/api/user/recharge/list [post]
func (h *AgentHandler) Recharges(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	var req dto.ApiPageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyInvalidParameters, err.Error()))
		return
	}

	list, total, err := h.svc.Recharges(c.Request.Context(), session.ID, req.Page, req.Limit)
	if err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyQueryFailed, err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": list, "total": total}))
}

// SwitchLang 切换代理界面语言
//
//	@Summary		切换语言
//	@Description	将前端选择的界面语言写入代理记录（promotion_agent.lang），语言标识仅支持 zh-cn / en
//	@Tags			user
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			Authorization	header		string						true	"登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）"	default(Bearer YOUR_TOKEN)
//	@Param			body			body		dto.AgentSwitchLangRequest	true	"语言标识"
//	@Success		200				{object}	Envelope					"code=0 表示写入成功"
//	@Router			/api/user/switch_lang [post]
func (h *AgentHandler) SwitchLang(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	var req dto.AgentSwitchLangRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyInvalidParameters, err.Error()))
		return
	}

	if err := h.svc.SwitchLang(c.Request.Context(), session.ID, req.Lang); err != nil {
		httpx.Fail(c, httpx.WithMsgKey(i18n.KeyUpdateFailed, err.Error()))
		return
	}
	httpx.Success(c)
}

// requireAgent 取代理会话，缺失时统一响应未登录并返回 nil（中间件已拦截，此处仅为兜底防御）
func requireAgent(c *gin.Context) *dto.AgentSession {
	session := middleware.GetAgent(c)
	if session == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMsgKey(i18n.KeyNotLoggedIn))
		return nil
	}
	return session
}
