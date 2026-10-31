package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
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
// channelSvc 提供公司数据权限口径：可见范围沿绑定公司与可见推广员推导，与渠道 / 用户列表保持一致
func NewPromotionCompanyHandler(svc *svcPromotion.PromotionCompanyService, channelSvc *svcPromotion.PromotionChannelService) *PromotionCompanyHandler {
	h := &PromotionCompanyHandler{svc: svc}
	h.Handler = handler.NewHandler(svc,
		handler.WithPreloads([]repository.Preload{
			{Association: "Admin"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "admin"},
		}),
		// 数据权限（口径对齐渠道列表）：超管看全部，公司账号看本公司，业务员账号看所属公司，未绑定推广体系的账号无可见数据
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
}
