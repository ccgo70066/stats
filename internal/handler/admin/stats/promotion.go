package stats

import (
	"context"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/gin-gonic/gin"
)

// StatsPromotionHandler 推广统计控制器
type StatsPromotionHandler struct {
	*handler.Handler[model.StatsPromotion]
}

// NewStatsPromotionHandler 创建推广统计控制器实例
// channelSvc 提供业务员数据权限口径：统计表只存 channel_id，可见范围直接按所属业务员判定，
// 与业务员列表保持完全一致（超管不受限，业务员账号只看自身，业务部门看自身与下级，其余账号零可见）
func NewStatsPromotionHandler(svc *svcStats.StatsPromotionService, channelSvc *svcPromotion.PromotionChannelService) *StatsPromotionHandler {
	h := &StatsPromotionHandler{}
	h.Handler = handler.NewHandler(svc,
		handler.WithAdapter(handler.Adapter{
			// 筛选条件预处理：业务部门条件展开为「自身与全部下级」（沿 pid 树），
			// 选中部门节点（如官方推广业务部）时才能命中其下级业务部门的明细，与业务员列表口径一致
			// 泛型 List 在数据权限条件追加之前调用本钩子：权限集合按账号绑定直取（公司账号非子树闭包），不可再下钻扩大可见范围
			FilterWheres: func(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
				return svcPromotion.ExpandPromoterWheres(ctx, "promotion_channel.promoter_id", groups)
			},
			// 列表响应追加全量汇总（summary），与列表共用同一套查询条件（含数据权限过滤）
			//Summary: func(ctx context.Context, opts service.Options) (any, error) {
			//	return svc.Summary(ctx, opts)
			//},
		}),
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionChannel"},
		}),
		// 后台只读（数据由队列 / 定时任务写入），读路径直接按本表 channel_id 下发过滤
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "channel_id",
			AdminIDsFunc: channelSvc.VisibleChannelIDs,
		}))
	return h
}

// RegisterRoutes 注册路由（仅列表，不提供添加 / 编辑 / 删除）
func (h *StatsPromotionHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
}
