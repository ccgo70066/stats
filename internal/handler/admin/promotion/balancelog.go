package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromotionBalancelogHandler 收益变动控制器
type PromotionBalancelogHandler struct {
	*handler.Handler[model.PromotionBalancelog]
	svc *svcPromotion.PromotionBalancelogService
}

// NewPromotionBalancelogHandler 创建收益变动控制器实例
func NewPromotionBalancelogHandler(svc *svcPromotion.PromotionBalancelogService) *PromotionBalancelogHandler {
	h := &PromotionBalancelogHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionChannel"},
			{Association: "Admin"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "promotion_channel", "admin"},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionBalancelogHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
