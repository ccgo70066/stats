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

// PromotionChannelHandler 推广渠道控制器
type PromotionChannelHandler struct {
	*handler.Handler[model.PromotionChannel]
	svc *svcPromotion.PromotionChannelService
}

// NewPromotionChannelHandler 创建推广渠道控制器实例
func NewPromotionChannelHandler(svc *svcPromotion.PromotionChannelService) *PromotionChannelHandler {
	h := &PromotionChannelHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionCompany"},
			{Association: "PromotionPromoter"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "promotion_company", "promotion_promoter"},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionChannelHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)

	// 设置渠道经验（独立权限节点 promotion/channel/set_score）
	group.POST("/set_score/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SetScore)
}

// SetScore 设置渠道经验: 以所选等级的充值门槛覆盖渠道经验并重算等级，变更原因记入积分变动日志
func (h *PromotionChannelHandler) SetScore(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	var req dto.ChannelSetScoreRequest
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
