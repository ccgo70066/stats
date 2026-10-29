package stats

import (
	"context"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/gin-gonic/gin"
)

// StatsPromotionHandler 推广统计控制器
type StatsPromotionHandler struct {
	*handler.Handler[model.StatsPromotion]
	svc *svcStats.StatsPromotionService
}

// NewStatsPromotionHandler 创建推广统计控制器实例
// channelSvc 提供渠道数据权限口径：统计表只存 channel_id，可见范围需沿所属渠道的对接专员判定，
// 与渠道列表保持完全一致（超管不受限，推广员看自身与下级，其余账号零可见）
func NewStatsPromotionHandler(svc *svcStats.StatsPromotionService, channelSvc *svcPromotion.PromotionChannelService) *StatsPromotionHandler {
	h := &StatsPromotionHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		// 列表响应追加全量汇总（summary），与列表共用同一套查询条件（含数据权限过滤）
		//handler.WithAdapter(handler.Adapter{
		//	Summary: func(ctx context.Context, opts service.Options) (any, error) {
		//		return svc.Summary(ctx, opts)
		//	},
		//}),
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionChannel"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "promotion_channel"},
		}),
		// 读路径经关联字段下发子查询过滤，写路径只按主键定位，需额外校验目标行归属渠道
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "promotion_channel.promoter_id",
			AdminIDsFunc: channelSvc.VisiblePromoterIDs,
			WriteChecker: func(ctx context.Context, adminID uint, pks []string) error {
				return svcPromotion.AssertChannelLinkedVisible[model.StatsPromotion](channelSvc, ctx, adminID, pks)
			},
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *StatsPromotionHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
