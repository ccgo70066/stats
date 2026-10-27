package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromotionCompanyHandler 推广公司控制器
type PromotionCompanyHandler struct {
	*handler.Handler[model.PromotionCompany]
	svc *svcPromotion.PromotionCompanyService
}

// NewPromotionCompanyHandler 创建推广公司控制器实例
func NewPromotionCompanyHandler(svc *svcPromotion.PromotionCompanyService) *PromotionCompanyHandler {
	h := &PromotionCompanyHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "Admin"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "admin"},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionCompanyHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
