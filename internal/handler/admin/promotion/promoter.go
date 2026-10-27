package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromotionPromoterHandler 推广员控制器
type PromotionPromoterHandler struct {
	*handler.Handler[model.PromotionPromoter]
	svc *svcPromotion.PromotionPromoterService
}

// NewPromotionPromoterHandler 创建推广员控制器实例
func NewPromotionPromoterHandler(svc *svcPromotion.PromotionPromoterService) *PromotionPromoterHandler {
	h := &PromotionPromoterHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionCompany"},
			{Association: "Admin"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "promotion_company", "admin"},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionPromoterHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
