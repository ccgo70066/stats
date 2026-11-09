package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromotionLevelHandler 业务员等级控制器
type PromotionLevelHandler struct {
	*handler.Handler[model.PromotionLevel]
	svc *svcPromotion.PromotionLevelService
}

// NewPromotionLevelHandler 创建业务员等级控制器实例
func NewPromotionLevelHandler(svc *svcPromotion.PromotionLevelService) *PromotionLevelHandler {
	h := &PromotionLevelHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id"},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionLevelHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
