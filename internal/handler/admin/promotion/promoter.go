package promotion

import (
	"context"
	"errors"
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/pkg/tree"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// PromotionPromoterHandler 业务部门控制器
type PromotionPromoterHandler struct {
	*handler.Handler[model.PromotionPromoter]
	svc *svcPromotion.PromotionPromoterService
}

// NewPromotionPromoterHandler 创建业务部门控制器实例
// channelSvc 提供业务部门数据权限口径：与业务员 / 用户列表同一集合（超管不受限，业务部门沿 pid 树看自身与下级，
// 公司账号看名下全部业务部门，其余账号无可见数据）
func NewPromotionPromoterHandler(svc *svcPromotion.PromotionPromoterService, channelSvc *svcPromotion.PromotionChannelService) *PromotionPromoterHandler {
	h := &PromotionPromoterHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithAdapter(handler.Adapter{
			// 筛选条件预处理：本页业务部门的下拉绑定自身主键 id，选中部门节点（如推广1组）时沿 pid 树
			// 展开为「自身与全部下级」，以保证列出该组及其名下业务部门的明细
			// 泛型 List 会在数据权限条件追加之前调用本钩子，权限集合（同样落在 id 字段）不会被重复下钻
			FilterWheres: func(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
				return svcPromotion.ExpandPromoterWheres(ctx, "id", groups)
			},
			// 控制器层数据适配器：将扁平列表按 PID 组装为 children 嵌套树（无需覆写 List 方法）
			List: func(ctx context.Context, data any, opts service.Options) (any, error) {
				promoters, ok := data.([]model.PromotionPromoter)
				if !ok {
					return data, nil
				}
				// 选择器下拉输出带树状分支前缀的平铺列表，以缩进表达上下级层级
				// id / p_id 归一为 uint，与 tree.Render 的根节点判定类型对齐
				if opts.Selector {
					data := make([]map[string]any, len(promoters))
					for i := range promoters {
						data[i] = map[string]any{
							"id":   promoters[i].ID,
							"p_id": uint(promoters[i].PID),
							"name": promoters[i].Name,
						}
					}
					return tree.Render(data, "id", "p_id", "name"), nil
				}
				// 表格列表组装为树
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
		}),
		// 数据权限：按可见业务部门集合（id）过滤，口径与业务员列表完全一致，
		// 保证公司 / 用户等页面的业务部门下拉只暴露当前账号权限范围内的选项
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "id",
			AdminIDsFunc: channelSvc.VisiblePromoterIDs,
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionPromoterHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)

	// 业务部门下拉数据源：仅登录验权，供权限受限账号（公司 / 业务部门）在筛选项与表单下拉中取业务部门选项，可见范围仍由业务部门数据权限收敛
	handler.RegisterDropdownRoute(h, group)

	// 用户列表搜索专用业务部门下拉：仅登录验权，不做数据权限收窄（与业务员 / search_options 同口径）
	group.POST("/search_options", middleware.AdminAuth(), h.ListUnlimited)

	// 当前登录管理员绑定的推广公司：供前端新增业务部门时锁定公司字段
	group.GET("/company", middleware.AdminAuth(), h.GetMyCompany)
}

// GetMyCompany 返回当前登录管理员绑定的推广公司 ID 列表（复用数据权限范围解析）
// 超管或未绑定公司的管理员返回空列表，前端据此不锁定公司字段
func (h *PromotionPromoterHandler) GetMyCompany(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	ids, err := h.GetDataLimitAdminIDs(c.Request.Context(), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	if ids == nil {
		ids = []uint{}
	}

	httpx.Success(c, httpx.WithData(gin.H{"company_ids": ids}))
}

// GetDataLimitAdminIDs 解析当前登录管理员直接绑定的推广公司 ID 集合（仅用于新增业务部门时锁定公司字段）：
// 超管或未绑定公司的管理员返回 nil（前端不锁定）；查不到绑定记录时同样按不锁定处理而非报错。
// 注：列表读路径的数据权限已改由业务员服务的 VisiblePromoterIDs 统一口径，不再经由本方法
func (h *PromotionPromoterHandler) GetDataLimitAdminIDs(ctx context.Context, adminID uint) ([]uint, error) {
	if super, err := permission.New().IsSuperAdmin(ctx, adminID); err != nil {
		return nil, err
	} else if super {
		return nil, nil
	}
	company, err := gorm.G[model.PromotionCompany](database.DB()).Where("admin_id = ?", adminID).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return []uint{}, nil
		}
		return nil, err
	}
	return []uint{company.ID}, nil
}
