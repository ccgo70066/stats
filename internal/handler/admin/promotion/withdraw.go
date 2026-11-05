package promotion

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromotionWithdrawHandler 渠道提现控制器：提现单列表 + 状态审核
// 提现单由渠道端接口写入，后台不提供增删改，只有通过 / 驳回 / 重发到账三种审核动作
type PromotionWithdrawHandler struct {
	*handler.Handler[model.PromotionWithdraw]
	svc *svcPromotion.PromotionWithdrawService
}

// NewPromotionWithdrawHandler 创建渠道提现控制器实例
// 数据权限沿用渠道口径（超管不受限，业务员看自身与下级，公司账号看名下业务员全部渠道），
// 判定依据为提现单内的业务员归属快照，无需跨表关联渠道
func NewPromotionWithdrawHandler(svc *svcPromotion.PromotionWithdrawService, channelSvc *svcPromotion.PromotionChannelService) *PromotionWithdrawHandler {
	h := &PromotionWithdrawHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionChannel"},
			// 嵌套预加载渠道所属公司与业务员，列表可直接取到两级名称而不必再按归属另查
			{Association: "PromotionChannel.PromotionCompany"},
			{Association: "PromotionChannel.PromotionPromoter"},
			{Association: "Admin"},
		}),
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "promoter_id",
			AdminIDsFunc: channelSvc.VisiblePromoterIDs,
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionWithdrawHandler) RegisterRoutes(group *gin.RouterGroup) {
	// 提现单由系统写入，只注册列表（权限节点 promotion/withdraw/read）
	handler.RegisterListRoute(h, group)

	// 审核提现单（独立权限节点 promotion/withdraw/audit）：资金动作仅限被授予审核节点的账号
	group.POST("/audit/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Audit)
}

// Audit 审核提现单：通过并执行到账 / 驳回并退回冻结金额 / 重发平台币到账
func (h *PromotionWithdrawHandler) Audit(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	var req dto.WithdrawAuditRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	// 目标单可见性由服务在动作前校验，与列表的数据权限口径完全一致
	if err := h.svc.Audit(c.Request.Context(), c.Param("pk"), req, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("审核失败: "+err.Error()))
		return
	}

	httpx.Success(c)
}
