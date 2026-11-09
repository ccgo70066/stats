package promotion

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromotionAgentHandler 推广代理控制器
type PromotionAgentHandler struct {
	*handler.Handler[model.PromotionAgent]
	svc *svcPromotion.PromotionAgentService
}

// NewPromotionAgentHandler 创建推广代理控制器实例
func NewPromotionAgentHandler(svc *svcPromotion.PromotionAgentService) *PromotionAgentHandler {
	h := &PromotionAgentHandler{svc: svc}
	h.Handler = handler.NewHandler[model.PromotionAgent](svc,
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id"},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionAgentHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)

	// 下拉选项数据源（只验登录不验节点）：供收益提现等跨模块表单选代理，口径对齐业务员
	handler.RegisterDropdownRoute(h, group)

	// 设置代理经验（独立权限节点 promotion/agent/set_score），口径对齐业务员
	group.POST("/set_score/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SetScore)

	// 代理变动记录（独立权限节点 promotion/agent/balance_log、promotion/agent/score_log）
	// 挂在本控制器下，有代理菜单权限的账号可单独获授，无需再授予日志菜单
	group.POST("/balance_log/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.BalanceLogs)
	group.POST("/score_log/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.ScoreLogs)

	// 代理收款账号（独立权限节点 promotion/agent/payment）：GET 读取、POST 保存，均按代理数据权限校验
	group.GET("/payment/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Payments)
	group.POST("/payment/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SavePayments)
}

// SetScore 设置代理经验: 以所选等级的充值门槛覆盖代理经验并重算等级，变更原因记入积分变动日志
func (h *PromotionAgentHandler) SetScore(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	var req dto.AgentSetScoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	if err := h.svc.SetScore(c.Request.Context(), c.Param("pk"), req.LevelID, req.Memo, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("设置失败: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// BalanceLogs 指定代理的收益变动记录
func (h *PromotionAgentHandler) BalanceLogs(c *gin.Context) {
	opts, adminID, ok := h.bindLogListRequest(c)
	if !ok {
		return
	}

	list, total, err := h.svc.BalanceLogs(c.Request.Context(), c.Param("pk"), opts, adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	respondAgentLogs(c, list, total)
}

// ScoreLogs 指定代理的积分变动记录
func (h *PromotionAgentHandler) ScoreLogs(c *gin.Context) {
	opts, adminID, ok := h.bindLogListRequest(c)
	if !ok {
		return
	}

	list, total, err := h.svc.ScoreLogs(c.Request.Context(), c.Param("pk"), opts, adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	respondAgentLogs(c, list, total)
}

// bindLogListRequest 变动记录列表的共用入参解析
// 服务层选项取自本控制器的配置，预加载由服务按记录模型重新指定
func (h *PromotionAgentHandler) bindLogListRequest(c *gin.Context) (service.Options, uint, bool) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return service.Options{}, 0, false
	}

	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return service.Options{}, 0, false
	}

	return h.BuildSerOpts(c, "List", req.Request), admin.ID, true
}

// respondAgentLogs 变动记录的统一响应体，与业务员变动记录结构保持一致
func respondAgentLogs(c *gin.Context, list any, total int64) {
	httpx.Success(c, httpx.WithData(gin.H{
		"list":  list,
		"total": total,
	}))
}

// Payments 指定代理的收款账号（银行卡 / 钱包各最多一条）
func (h *PromotionAgentHandler) Payments(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	list, err := h.svc.AgentPayments(c.Request.Context(), c.Param("pk"), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{"list": list}))
}

// SavePayments 保存指定代理的收款账号
func (h *PromotionAgentHandler) SavePayments(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	var req dto.AgentPaymentSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	if err := h.svc.SaveAgentPayments(c.Request.Context(), c.Param("pk"), req, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("保存失败: "+err.Error()))
		return
	}

	httpx.Success(c)
}
