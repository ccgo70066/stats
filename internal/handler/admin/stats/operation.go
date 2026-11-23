package stats

import (
	"context"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/gin-gonic/gin"
)

// StatsOperationHandler 运营统计控制器
type StatsOperationHandler struct {
	*handler.Handler[model.StatsOperation]
	svc *svcStats.StatsOperationService
}

// NewStatsOperationHandler 创建运营统计控制器实例
// channelSvc 提供业务员数据权限口径：统计表只存 channel_id，可见范围直接按所属业务员判定，
// 与业务员列表保持完全一致（超管不受限，业务员账号只看自身，业务部门看自身与下级，其余账号零可见）
func NewStatsOperationHandler(svc *svcStats.StatsOperationService, channelSvc *svcPromotion.PromotionChannelService) *StatsOperationHandler {
	h := &StatsOperationHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithAdapter(handler.Adapter{
			// 筛选条件预处理：业务部门条件展开为「自身与全部下级」（沿 pid 树），
			// 选中部门节点（如官方推广业务部）时才能命中其下级业务部门的明细，与业务员下拉口径一致
			FilterWheres: func(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
				return svcPromotion.ExpandPromoterWheres(ctx, "promotion_channel.promoter_id", groups)
			},
		}),
		// 后台只读（数据由队列 / 定时任务写入），读路径直接按本表 channel_id 下发过滤
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "channel_id",
			AdminIDsFunc: channelSvc.VisibleChannelIDs,
		}))
	return h
}

// List 运营统计列表：不区分业务员，覆写通用实现，按日对命中明细做各项指标合计
// 因聚合不走泛型的 svc.List / svc.Count，本方法无法直接复用泛型 List，
// 但仍通过 ApplyFilterWheres 执行同一份筛选条件预处理钩子，保证展开仍早于数据权限条件追加
// （权限集合按账号绑定直取，公司账号非子树闭包，不可再下钻扩大可见范围）
// 查询条件（业务部门 / 业务员 / 日期等）与数据权限过滤均以 WHERE 下发在分组前，
// 选定业务部门时合计其名下全部业务员，选定业务员时仅合计该业务员，其余口径依此类推
func (h *StatsOperationHandler) List(c *gin.Context) {
	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	ctx := c.Request.Context()
	opts := h.BuildSerOpts(c, "List", req.Request)

	wheres, err := h.ApplyFilterWheres(ctx, opts.Wheres)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("filter processing failed: "+err.Error()))
		return
	}
	opts.Wheres = wheres

	if err := h.ApplyDataLimitFilter(c, &opts); err != nil {
		httpx.Fail(c, httpx.WithMessage("data permission check failed: "+err.Error()))
		return
	}

	list, err := h.svc.DailyAggregate(ctx, opts)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	total, err := h.svc.DailyCount(ctx, opts)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("count query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{
		"list":  list,
		"total": total,
	}))
}

// RegisterRoutes 注册路由（仅列表，不提供添加 / 编辑 / 删除；列表由上方自定义 List 接管）
func (h *StatsOperationHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
}
