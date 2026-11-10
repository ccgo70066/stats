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

// StatsAgentHandler 代理统计控制器
type StatsAgentHandler struct {
	*handler.Handler[model.StatsAgent]
}

// NewStatsAgentHandler 创建代理统计控制器实例
// channelSvc 提供与推广统计一致的数据权限口径：统计表只存 agent_id，可见范围沿所属代理判定，
// 代理无 channel 外键而以其 code 列（即业务员编码）归属，因此按可见业务员编码过滤，
// 超管不受限、业务员账号只看自身、业务部门看自身与下级、公司看名下业务部门、其余账号零可见
func NewStatsAgentHandler(svc *svcStats.StatsAgentService, channelSvc *svcPromotion.PromotionChannelService) *StatsAgentHandler {
	h := &StatsAgentHandler{}
	h.Handler = handler.NewHandler(svc,
		handler.WithAdapter(handler.Adapter{
			// 筛选条件预处理：代理 company_id / promoter_id 列恒为 0，按其筛选必然查不到；
			// 把公司 / 业务部门级联条件改写为「agent_id IN (归属业务员编码对应的代理主键集合)」
			// （业务部门先沿 pid 树下钻展开，与数据权限口径一致）
			// 泛型 List 在数据权限条件追加之前调用本钩子：权限集合按账号绑定直取，不可再下钻扩大可见范围
			FilterWheres: func(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
				return svcPromotion.ExpandStatsAgentCascadeWheres(ctx, groups)
			},
		}),
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionAgent"},
			// 嵌套预加载业务员：代理无 channel 外键、以 code 归属业务员，列表展示业务员名称需沿该关联取 name
			{Association: "PromotionAgent.PromotionChannel"},
		}),
		// 后台只读（数据由统计写入），读路径经关联字段下发子查询过滤
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:            handler.DataLimitAuth,
			Field:           "promotion_agent.code",
			AdminValuesFunc: channelSvc.VisibleChannelCodes,
		}))
	return h
}

// RegisterRoutes 注册路由（仅列表，不提供添加 / 编辑 / 删除）
func (h *StatsAgentHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
}
