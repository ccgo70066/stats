package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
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
	h.Handler = handler.NewHandler(svc,
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id"},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionAgentHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
