package user

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	svcUser "github.com/ai-go-hub/ai-go-admin/internal/service/admin/user"

	"github.com/gin-gonic/gin"
)

// RechargeHandler 用户充值记录控制器
// 数据来自外部业务库 aa_payx_order，仅提供对账用的只读列表，不注册泛型基类的增删改查路由
// （嵌入基类仅为遵循分层约定并复用其选项构建等能力）
type RechargeHandler struct {
	*handler.Handler[biz.PayxOrder]
	svc *svcUser.RechargeService
}

// NewRechargeHandler 创建用户充值记录控制器实例
func NewRechargeHandler(svc *svcUser.RechargeService) *RechargeHandler {
	h := &RechargeHandler{svc: svc}
	h.Handler = handler.NewHandler[biz.PayxOrder](nil)
	return h
}

// RegisterRoutes 注册路由
func (h *RechargeHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
}

// List 充值记录列表（仅支付成功，按数据权限限定可见业务员）
func (h *RechargeHandler) List(c *gin.Context) {
	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	list, total, amountSum, err := h.svc.ListRows(c.Request.Context(), h.BuildSerOpts(c, "List", req.Request), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{
		"list":    list,
		"total":   total,
		"summary": gin.H{"amount": amountSum},
	}))
}
