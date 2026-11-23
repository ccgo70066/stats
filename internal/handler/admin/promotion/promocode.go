package promotion

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromocodeHandler 促销码控制器
// 数据位于外部业务库 aa_payx_promocode，列表按所属用户的业务员编码施加数据权限，
// 新增/编辑选择用户时同样套用数据权限限制，比例类型受业务库 aa_config 的 promocode_max_limit 封顶
type PromocodeHandler struct {
	*handler.Handler[biz.PayxPromocode]
	svc *svcPromotion.PromocodeService
}

// NewPromocodeHandler 创建促销码控制器实例
func NewPromocodeHandler(svc *svcPromotion.PromocodeService) *PromocodeHandler {
	h := &PromocodeHandler{svc: svc}
	h.Handler = handler.NewHandler[biz.PayxPromocode](svc)
	return h
}

// RegisterRoutes 注册路由
func (h *PromocodeHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
	group.POST("/create", middleware.AdminAuth(), middleware.AdminPermission(), h.Create)
	group.POST("/update/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Update)
	group.POST("/delete", middleware.AdminAuth(), middleware.AdminPermission(), h.Delete)
	group.GET("/get/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Get)
	// 比例封顶值：供前端表单设置数值输入上限（仅登录校验）
	group.GET("/max_limit", middleware.AdminAuth(), h.MaxLimit)
}

// List 促销码列表（按数据权限限定所属用户可见范围）
func (h *PromocodeHandler) List(c *gin.Context) {
	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	list, total, err := h.svc.ListRows(c.Request.Context(), h.BuildSerOpts(c, "List", req.Request), adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{
		"list":  list,
		"total": total,
	}))
}

// Get 单条促销码（编辑回显，按数据权限校验可见性）
func (h *PromocodeHandler) Get(c *gin.Context) {
	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	row, err := h.svc.GetRow(c.Request.Context(), adminID, c.Param("pk"))
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("record not found: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{"row": row}))
}

// Create 新增促销码
func (h *PromocodeHandler) Create(c *gin.Context) {
	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	var req dto.PromocodeFormRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.CreateRow(c.Request.Context(), adminID, req); err != nil {
		httpx.Fail(c, httpx.WithMessage("create failed: "+err.Error()))
		return
	}
	httpx.Success(c)
}

// Update 编辑促销码
func (h *PromocodeHandler) Update(c *gin.Context) {
	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	var req dto.PromocodeFormRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.UpdateRow(c.Request.Context(), adminID, c.Param("pk"), req); err != nil {
		httpx.Fail(c, httpx.WithMessage("update failed: "+err.Error()))
		return
	}
	httpx.Success(c)
}

// Delete 批量删除促销码
func (h *PromocodeHandler) Delete(c *gin.Context) {
	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	var req handler.DeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.DeleteRows(c.Request.Context(), adminID, req.PrimaryKeyValues); err != nil {
		httpx.Fail(c, httpx.WithMessage("delete failed: "+err.Error()))
		return
	}
	httpx.Success(c)
}

// MaxLimit 返回比例类型的封顶值，供前端表单设置输入上限
func (h *PromocodeHandler) MaxLimit(c *gin.Context) {
	max, ok, err := h.svc.MaxLimit(c.Request.Context())
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"max_limit": max, "enabled": ok}))
}

// currentAdmin 获取当前登录管理员 ID，未登录时直接响应并返回 false
func (h *PromocodeHandler) currentAdmin(c *gin.Context) (uint, bool) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return 0, false
	}
	return admin.ID, true
}
