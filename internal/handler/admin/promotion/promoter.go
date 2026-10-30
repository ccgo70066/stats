package promotion

import (
	"context"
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
		// 数据权限：自定义 auth 范围，仅可见当前登录用户所属公司（company_id）下的推广员
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "company_id",
			AdminIDsFunc: h.GetDataLimitAdminIDs,
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionPromoterHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)

	// 当前登录管理员绑定的推广公司：供前端新增推广员时锁定公司字段
	group.GET("/company", middleware.AdminAuth(), h.GetMyCompany)
}

// GetMyCompany 返回当前登录管理员绑定的推广公司 ID 列表（复用数据权限范围解析）
// 超管或未绑定公司的管理员返回空列表，前端据此不锁定公司字段
func (h *PromotionPromoterHandler) GetMyCompany(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	ids, err := h.GetDataLimitAdminIDs(c.Request.Context(), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}
	if ids == nil {
		ids = []uint{}
	}

	httpx.Success(c, httpx.WithData(gin.H{"company_ids": ids}))
}

// GetDataLimitAdminIDs 自定义数据权限可见范围：
// 超管返回 nil（不受限，可见全部）；否则通过当前登录管理员找到其对应推广员记录，
// 返回这些记录所属的公司 ID 集合，供 auth 模式按 company_id 过滤（即只能看到本公司数据）。
// 未匹配到任何公司时返回空切片（而非 nil），表示无任何可见数据而非不限制。
func (h *PromotionPromoterHandler) GetDataLimitAdminIDs(ctx context.Context, adminID uint) ([]uint, error) {
	if super, err := permission.New().IsSuperAdmin(ctx, adminID); err != nil {
		return nil, err
	} else if super {
		return nil, nil
	}
	company, err := gorm.G[model.PromotionCompany](database.DB()).Where("admin_id = ?", adminID).First(ctx)
	if err != nil {
		return nil, err
	}
	return []uint{company.ID}, nil
}
