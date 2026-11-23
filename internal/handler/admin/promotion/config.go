package promotion

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/bindx"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcRoutine "github.com/ai-go-hub/ai-go-admin/internal/service/admin/routine"

	"github.com/gin-gonic/gin"
)

// promotionConfigGroup 推广配置在 configs 表中的固定分组名
const promotionConfigGroup = "promotion"

// ConfigHandler 推广配置控制器：复用系统配置的服务与仓储，仅展示/维护 promotion 分组
type ConfigHandler struct {
	*handler.Handler[model.Config]
	svc  *svcRoutine.ConfigService
	repo *repoCommon.ConfigRepository
}

// NewConfigHandler 创建推广配置控制器实例
func NewConfigHandler(svc *svcRoutine.ConfigService, repo *repoCommon.ConfigRepository) *ConfigHandler {
	return &ConfigHandler{
		Handler: handler.NewHandler(svc),
		svc:     svc,
		repo:    repo,
	}
}

// RegisterRoutes 注册路由（不使用通用 CRUD 注册，create 需锁定分组、sort 不开放）
func (h *ConfigHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
	group.POST("/create", middleware.AdminAuth(), middleware.AdminPermission(), h.Create)
	group.POST("/delete", middleware.AdminAuth(), middleware.AdminPermission(), h.Delete)
	group.POST("/update/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Update)
}

// List 返回推广分组配置列表，输出结构与系统配置一致（仅含 promotion 分组）
func (h *ConfigHandler) List(c *gin.Context) {
	configs, err := h.svc.List(c.Request.Context(), service.Options{
		Limit:     999999,
		SortField: "weigh",
		SortOrder: "desc",
	})
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query config failed: "+err.Error()))
		return
	}

	// 获取分组定义，仅保留推广分组
	allGroups, err := h.repo.GetConfigGroups(c.Request.Context())
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query config groups failed: "+err.Error()))
		return
	}

	groupItems := make(map[string][]model.Config)
	for _, cfg := range configs {
		groupItems[cfg.Group] = append(groupItems[cfg.Group], cfg)
	}

	var list []any
	configGroupMap := make(map[string]string)
	for _, g := range allGroups {
		if g.Key != promotionConfigGroup {
			continue
		}
		list = append(list, gin.H{
			"name":    g.Key,
			"title":   g.Value,
			"configs": groupItems[g.Key],
		})
		configGroupMap[g.Key] = g.Value
	}

	httpx.Success(c, httpx.WithData(gin.H{
		"list":        list,
		"configGroup": configGroupMap,
	}))
}

// Update 按推广分组批量更新配置值，路径参数 pk 固定为 promotion
func (h *ConfigHandler) Update(c *gin.Context) {
	if c.Param("pk") != promotionConfigGroup {
		httpx.Fail(c, httpx.WithMessage("group not found"))
		return
	}

	var entity map[string]string
	if err := c.ShouldBindJSON(&entity); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.BatchSave(c.Request.Context(), promotionConfigGroup, entity); err != nil {
		httpx.Fail(c, httpx.WithMessage("update failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithMessage("config items on this page updated successfully"))
}

// Create 新增配置项，强制归属到 promotion 分组
func (h *ConfigHandler) Create(c *gin.Context) {
	body, err := c.GetRawData()
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	var tri bindx.Tri[model.Config]
	if err := bindx.ShouldBindTri(body, &tri); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	// 锁定分组，防止经推广配置入口把配置项写入其他分组
	tri.Model.Group = promotionConfigGroup

	opts := h.BuildSerOpts(c, "Create", handler.Request{})
	if err := h.svc.Create(c.Request.Context(), &tri, opts); err != nil {
		httpx.Fail(c, httpx.WithMessage("create failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}
