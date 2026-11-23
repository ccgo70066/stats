package api

import (
	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// WithdrawHandler 代理提现控制器：提现须知 / 平台币目标用户检索 / 申请提现 / 提现历史
// 代理身份恒取登录会话，提现方式与金额由代理提交，收款信息取后台已维护账号的快照，
// 资金动作（冻结扣减、免审核直发）全部在服务层事务内完成
type WithdrawHandler struct {
	svc *svcPromotion.PromotionAgentWithdrawService
}

// NewWithdrawHandler 创建代理提现控制器实例
// 服务与后台代理提现管理共用同一实例，保证两端的资金口径与状态机完全一致
func NewWithdrawHandler(svc *svcPromotion.PromotionAgentWithdrawService) *WithdrawHandler {
	return &WithdrawHandler{svc: svc}
}

// RegisterRoutes 注册代理提现路由（均需登录认证）
func (h *WithdrawHandler) RegisterRoutes(group *gin.RouterGroup) {
	authed := group.Group("", middleware.AgentAuth())
	authed.GET("/user/withdraw/rule", h.Rule)
	authed.POST("/user/withdraw/user/list", h.Users)
	authed.POST("/user/withdraw/apply", h.Apply)
	authed.POST("/user/withdraw/list", h.List)
}

// Rule 提现须知
//
// @Summary       提现须知
// @Description   当前登录代理的提现前置信息：可提现余额、单笔最低提现额、手续费百分比、银行卡/钱包与平台币的免审核额度、最新落库的银行卡 / 钱包收款信息（payments）与绑定的平台用户 ID（coin_user_id）
// @Description   额度取自推广分组配置，未配置按零值下发（最低额 0 表示不设下限、费率 0 表示不收手续费、免审核额度 0 表示该方式一律人工审核）
// @Tags         withdraw
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Success      200   {object}  withdrawRuleResp  "须知数据"
// @Router       /api/user/withdraw/rule [get]
func (h *WithdrawHandler) Rule(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	rule, err := h.svc.RuleByAgent(c.Request.Context(), session.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(rule))
}

// Users 平台币提现的目标用户检索
//
// @Summary       提现用户检索
// @Description   平台币提现时检索到账用户，返回全量用户中状态正常的普通用户与主播（不限归属业务员），最多 20 条
// @Description   键值同时模糊匹配用户 ID 与昵称（整型 ID 先转文本再比较）
// @Tags         withdraw
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Param        body  body      dto.WithdrawUserSearchRequest   true  "检索键值"
// @Success      200   {object}  withdrawUserListResp            "候选用户列表"
// @Router       /api/user/withdraw/user/list [post]
func (h *WithdrawHandler) Users(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	var req dto.WithdrawUserSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	list, err := h.svc.SearchCoinUsers(c.Request.Context(), req.Keyword)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": list}))
}

// Apply 申请提现
//
// @Summary       申请提现
// @Description   提交提现申请：type=bank 银行卡、wallet 钱包、coin 平台币。银行卡随 bank 字段、钱包随 wallet 字段传入收款信息，服务端按方式落库供 rule 回显，未传入时回退使用已维护账号；平台币须提交状态正常的普通用户或主播 ID（不限归属，仅本笔到账使用）
// @Description   提交即在事务内冻结扣减可提现余额并写一条收益变动日志（驳回原额退回）；申请金额不超过对应方式的免审核额度时直接置为已到账
// @Description   实际到账金额 = 申请金额 - 手续费（按 withdraw_fee_rate 百分比计算），金额过小导致到账不为正时拒绝申请
// @Tags         withdraw
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Param        body  body      dto.WithdrawApplyRequest   true  "提现申请"
// @Success      200   {object}  withdrawApplyResp          "受理结果；余额不足、收款信息不完整等为 code=1"
// @Router       /api/user/withdraw/apply [post]
func (h *WithdrawHandler) Apply(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	var req dto.WithdrawApplyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	result, err := h.svc.ApplyByAgent(c.Request.Context(), session.ID, req)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("withdrawal application failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(result))
}

// List 本代理提现历史
//
// @Summary       提现历史
// @Description   本代理的提现单列表，按 ID 倒序分页；代理身份取自登录会话，不接受前端指定
// @Description   可选过滤：type 提现方式（bank=银行卡、wallet=钱包、coin=平台币）、status 状态档位（applying=申请中、success=成功、failed=失败、rejected=拒绝）、date 日期档位（current_month=当月、last_month=上一个月、recent_3months=近三月），空值不过滤
// @Description   状态口径：0=待审核、1=已到账、2=已驳回、3=到账异常（平台币发放失败，待后台重发）、4=处理中（发放途中，稍后刷新可见最终状态）；档位映射：applying→0、success→1、failed→3、rejected→2
// @Description   日期区间按服务端本地时区的自然月切分（左闭右开）：当月=本月一号零点起，上一个月=上月整月，近三月=含本月的三个自然月
// @Tags         withdraw
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        Authorization  header    string  true  "登录令牌，需带 Bearer 前缀（Bearer + 空格 + 令牌）" default(Bearer YOUR_TOKEN)
// @Param        body  body      dto.WithdrawListRequest    true  "分页参数（page 缺省 1，limit 缺省 10、上限 100）与过滤条件"
// @Success      200   {object}  withdrawListResp      "列表数据"
// @Router       /api/user/withdraw/list [post]
func (h *WithdrawHandler) List(c *gin.Context) {
	session := requireAgent(c)
	if session == nil {
		return
	}

	var req dto.WithdrawListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}
	req.Page, req.Limit = clampPage(req.Page), clampLimit(req.Limit)

	list, total, err := h.svc.ListByAgent(c.Request.Context(), session.ID, req)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": list, "total": total}))
}

// clampPage 归一页码，缺省首页
func clampPage(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

// clampLimit 归一每页条数，缺省 10、上限 100，口径与代理中心其他列表一致
func clampLimit(limit int) int {
	if limit < 1 {
		return 10
	}
	if limit > 100 {
		return 100
	}
	return limit
}
