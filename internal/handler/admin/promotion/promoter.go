package promotion

import (
	"context"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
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
		handler.WithAdapter(handler.Adapter{
			// 控制器层数据适配器：将扁平列表按 PID 组装为 children 嵌套树（无需覆写 List 方法）
			List: func(ctx context.Context, data any, opts service.Options) (any, error) {
				promoters, ok := data.([]model.PromotionPromoter)
				if !ok {
					return data, nil
				}
				// 选择器下拉保持扁平列表，保证各层级均可被选；表格列表组装为树
				if opts.Selector {
					return promoters, nil
				}
				return model.BuildPromoterTree(promoters), nil
			},
		}),
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionPromoter"},
			{Association: "PromotionCompany"},
			{Association: "Admin"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "children", "promotion_promoter", "promotion_company", "admin"},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionPromoterHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
