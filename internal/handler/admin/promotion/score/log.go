package score

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcScore "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion/score"

	"github.com/gin-gonic/gin"
)

// PromotionScoreLogHandler 积分变动控制器
type PromotionScoreLogHandler struct {
	*handler.Handler[model.PromotionScoreLog]
	svc *svcScore.PromotionScoreLogService
}

// NewPromotionScoreLogHandler 创建积分变动控制器实例
func NewPromotionScoreLogHandler(svc *svcScore.PromotionScoreLogService) *PromotionScoreLogHandler {
	h := &PromotionScoreLogHandler{svc: svc}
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
func (h *PromotionScoreLogHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
