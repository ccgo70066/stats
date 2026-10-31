package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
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
		// 后台只读（数据由队列 / 定时任务写入），读路径经关联字段下发子查询过滤
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "promotion_channel.promoter_id",
			AdminIDsFunc: channelSvc.VisiblePromoterIDs,
		}))
	return h
}

// List 推广统计列表：覆写通用实现，仅追加业务员条件展开，其余流程与泛型 List 保持一致
// 若后续重新启用 Summary 等适配器钩子，需在本方法内同步调用（泛型实现里的适配器逻辑不随覆写自动生效）
func (h *StatsPromotionHandler) List(c *gin.Context) {
	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	ctx := c.Request.Context()
	opts := h.BuildSerOpts(c, "List", req.Request)

	// 业务员条件展开为「自身与全部下级」：选中部门节点（如官方推广业务部）时命中其下级业务员的明细，与渠道下拉口径一致
	// 展开须在权限条件追加之前：权限集合按账号绑定直取（公司账号非子树闭包），不可再下钻扩大可见范围
	var err error
	if opts.Wheres, err = svcPromotion.ExpandPromoterWheres(ctx, "promotion_channel.promoter_id", opts.Wheres); err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	if err := h.ApplyDataLimitFilter(c, &opts); err != nil {
		httpx.Fail(c, httpx.WithMessage("数据权限校验失败: "+err.Error()))
		return
	}

	list, err := h.svc.List(ctx, opts)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	total, err := h.svc.Count(ctx, opts)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("总数查询失败: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{
		"list":  list,
		"total": total,
	}))
}

// RegisterRoutes 注册路由（仅列表，不提供添加 / 编辑 / 删除；列表由上方自定义 List 接管）
func (h *StatsPromotionHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
}
