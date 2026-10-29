package promotion

import (
	"context"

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
// channelSvc 提供渠道数据权限口径：收益变动只存 channel_id，可见范围需沿所属渠道的对接专员判定，
// 与渠道列表保持完全一致（超管不受限，推广员看自身与下级，其余账号零可见）
func NewPromotionBalancelogHandler(svc *svcPromotion.PromotionBalancelogService, channelSvc *svcPromotion.PromotionChannelService) *PromotionBalancelogHandler {
	h := &PromotionBalancelogHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionChannel"},
			{Association: "Admin"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "promotion_channel", "admin"},
		}),
		// 读路径经关联字段下发子查询过滤，写路径只按主键定位，需额外校验目标行归属渠道
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "promotion_channel.promoter_id",
			AdminIDsFunc: channelSvc.VisiblePromoterIDs,
			WriteChecker: func(ctx context.Context, adminID uint, pks []string) error {
				return svcPromotion.AssertChannelLinkedVisible[model.PromotionBalancelog](channelSvc, ctx, adminID, pks)
			},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionBalancelogHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
