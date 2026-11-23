package user

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	svcUser "github.com/ai-go-hub/ai-go-admin/internal/service/admin/user"

	"github.com/gin-gonic/gin"
)

// DashboardHandler 控制台 KPI 汇总控制器
// 数据来自外部业务库且仅按数据权限白名单聚合，无列表查询条件，
// 故不注册泛型基类的增删改查路由（嵌入基类仅为遵循分层约定）
type DashboardHandler struct {
	*handler.Handler[biz.User]
	svc *svcUser.DashboardService
}

// NewDashboardHandler 创建控制台 KPI 汇总控制器实例
func NewDashboardHandler(svc *svcUser.DashboardService) *DashboardHandler {
	h := &DashboardHandler{svc: svc}
	h.Handler = handler.NewHandler[biz.User](nil)
	return h
}

// RegisterRoutes 注册路由
func (h *DashboardHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/summary", middleware.AdminAuth(), h.Summary)
}

// Summary 控制台 KPI 汇总（总用户数 / 今日新增用户数 / 总充值金额 / 今日充值金额，按数据权限限定可见范围）
func (h *DashboardHandler) Summary(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	summary, err := h.svc.Summary(c.Request.Context(), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(summary))
}
