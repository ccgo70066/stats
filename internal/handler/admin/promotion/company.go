package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromotionCompanyHandler 推广公司控制器
type PromotionCompanyHandler struct {
	*handler.Handler[model.PromotionCompany]
	svc *svcPromotion.PromotionCompanyService
}

// NewPromotionCompanyHandler 创建推广公司控制器实例
// channelSvc 提供公司数据权限口径：可见范围沿绑定公司与可见业务部门推导，与业务员 / 用户列表保持一致
func NewPromotionCompanyHandler(svc *svcPromotion.PromotionCompanyService, channelSvc *svcPromotion.PromotionChannelService) *PromotionCompanyHandler {
	h := &PromotionCompanyHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "Admin"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "admin"},
		}),
		// 数据权限（口径对齐业务员列表）：超管看全部，公司账号看本公司，业务部门账号看所属公司，未绑定推广体系的账号无可见数据
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "id",
			AdminIDsFunc: channelSvc.VisibleCompanyIDs,
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionCompanyHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)

	// 推广公司下拉数据源：仅登录验权，供权限受限账号（公司 / 业务部门）在筛选项与表单下拉中取公司选项，可见范围仍由公司数据权限收敛
	handler.RegisterDropdownRoute(h, group)

	// 用户列表搜索专用公司下拉：仅登录验权，不做数据权限收窄（与业务员 / search_options 同口径）
	group.POST("/search_options", middleware.AdminAuth(), h.ListUnlimited)
}
