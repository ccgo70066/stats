package handler

import (
	"context"

	"github.com/ai-go-hub/ai-go-admin/internal/kit/bindx"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterBaseRoutes 注册通用 CRUD 路由
// 只使用 GET、POST，不使用 PUT、DELETE 等请求方式（除 GET/POST 外的请求方式，在国内的 CDN/全站加速 等场景兼容性极差）
func RegisterBaseRoutes(h IHandler, group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
	group.POST("/create", middleware.AdminAuth(), middleware.AdminPermission(), h.Create)
	group.POST("/delete", middleware.AdminAuth(), middleware.AdminPermission(), h.Delete)
	group.POST("/sort", middleware.AdminAuth(), middleware.AdminPermission(), h.Sort)

	group.GET("/get/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Get)
	group.POST("/update/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Update)
}

// RegisterListRoute 注册列表路由
// 供统计、日志等由系统写入、后台不提供增删改的模块使用，对应控制器无需注册 get / create / update / delete / sort
func RegisterListRoute(h IHandler, group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
}

// RegisterDropdownRoute 注册下拉选择器数据源路由（POST /options，复用列表实现）
// 只校验登录、不校验权限节点：下拉选项属于「取候选值」而非「看业务数据」，
// 权限受限的账号（如推广公司 / 业务部门）通常没有对应模块的 list / read 节点，若走 /list 会在挂载时直接 403。
// 返回内容仍受控制器数据权限（WithDataLimit）约束，不会因此越权暴露他人数据
func RegisterDropdownRoute(h IHandler, group *gin.RouterGroup) {
	group.POST("/options", middleware.AdminAuth(), h.List)
}

// IHandler 通用控制器接口
type IHandler interface {
	Get(c *gin.Context)
	List(c *gin.Context)
	Create(c *gin.Context)
	Update(c *gin.Context)
	Delete(c *gin.Context)
	Sort(c *gin.Context)
}

// Handler 通用控制器
type Handler[T any] struct {
	svc service.IService[T]
	cfg HandlerConfig
}

// Adapter 声明对应方法的数据适配器
type Adapter struct {
	Get func(context.Context, any, service.Options) (any, error)
	// List 加工列表数据，入参为原始记录切片
	List func(context.Context, any, service.Options) (any, error)
	// Summary 全量汇总数据，与列表共用同一套查询条件（含数据权限过滤），返回值追加到列表响应的 summary 键
	Summary func(context.Context, service.Options) (any, error)
	// FilterWheres 列表筛选条件预处理，在数据权限条件追加之前调用，返回改写后的条件组
	// 用于「筛选条件需要展开为更大范围」的场景，如按业务部门树筛选时把选中的部门节点展开为自身与全部下级
	// 时序约束：必须先于数据权限条件追加执行，以免权限集合（与业务筛选同字段时）被再次展开而意外扩大可见范围
	// 泛型 List 自动执行本钩子；覆写 List 的自定义列表（如按日聚合的运营统计）需自行调用 ApplyFilterWheres
	FilterWheres func(context.Context, []service.WhereGroup) ([]service.WhereGroup, error)
}

// ActionFields 声明对应方法的 Omit / Select 字段列表
type ActionFields struct {
	Get    []string
	List   []string
	Update []string
	Create []string
}

// ExtensionResolver 扩展参数解析函数
type ExtensionResolver func(c *gin.Context) any

// DataLimitMode 数据限制模式
type DataLimitMode string

const (
	DataLimitOff      DataLimitMode = ""         // 关闭（默认）：不做数据限制
	DataLimitPersonal DataLimitMode = "personal" // 仅当前管理员自己的数据
	DataLimitAuth     DataLimitMode = "auth"     // 当前管理员 + 其下级分组下的管理员数据
)

// DataLimitConfig 数据权限限制配置
type DataLimitConfig struct {
	Mode     DataLimitMode // 限制模式，默认关闭
	Field    string        // 限制字段（数据库列名 / json 键），为空默认 "admin_id"
	AutoFill bool          // 数据开启时是否自动填充限制字段为当前管理员 ID
	// AdminIDsFunc 自定义 auth 模式下可见 ID 的获取逻辑（返回的 ID 集与 Field 匹配，以 IN 过滤）
	// 为 nil 时使用默认实现 permission.GetDataLimitAdminIDs（按管理员分组树推导）
	AdminIDsFunc func(ctx context.Context, adminID uint) ([]uint, error)
	// AdminValuesFunc 同 AdminIDsFunc，但 Field 为文本列（如业务员编码）时以字符串集合过滤
	// 两者同时配置时 AdminIDsFunc 优先；返回 nil 表示不受限
	AdminValuesFunc func(ctx context.Context, adminID uint) ([]string, error)
	// WriteChecker 写操作（Update / Delete / Sort）的目标行可见性校验，pks 为本次操作涉及的主键集合
	// 读路径靠追加过滤条件天然受限，写路径只按主键定位，需要额外的目标行校验；为 nil 时写操作不限制
	WriteChecker func(ctx context.Context, adminID uint, pks []string) error
}

// HandlerConfig 通用控制器配置
type HandlerConfig struct {
	Adapter           Adapter              // 数据适配器
	OmitFields        ActionFields         // 出入库黑名单字段
	SelectFields      ActionFields         // 出入库白名单字段
	Preloads          []repository.Preload // 预加载关联配置
	ExtensionResolver ExtensionResolver    // 任意自定义扩展数据的解析函数
	DataLimit         DataLimitConfig      // 数据权限限制配置
}

// Option 通用控制器选项函数
type Option func(*HandlerConfig)

// Request 通用控制器请求体
type Request struct {
	Page             int                  `json:"page"`     // 页码
	Limit            int                  `json:"limit"`    // 每页条数
	Sort             string               `json:"sort"`     // 排序字段
	Order            string               `json:"order"`    // 排序方式
	Wheres           []service.WhereGroup `json:"wheres"`   // 查询条件组
	Selector         bool                 `json:"selector"` // 是否为来自选择器的查询
	PrimaryKeyValue  string               `json:"pk"`       // 主键值，前端传递简写 pk 即可
	PrimaryKeyValues []string             `json:"pks"`      // 主键值切片
}

// ListRequest 列表查询请求体
type ListRequest struct {
	Request
	PrimaryKeyValue  string   `json:"-"`
	PrimaryKeyValues []string `json:"-"`
}

// DeleteRequest 批量删除请求体
type DeleteRequest struct {
	PrimaryKeyValues []string `json:"pks" binding:"required,min=1"`
}

// SortRequest 拖动排序请求体
type SortRequest struct {
	Request
	Move      string `json:"move" binding:"required"`                    // 被拖动行主键
	Target    string `json:"target" binding:"required"`                  // 目标行主键
	Direction string `json:"direction" binding:"required,oneof=up down"` // 拖动方向
	Weigh     int64  `json:"weigh"`                                      // 目标行当前权重值
}

// WithAdapter 设置各动作的数据适配函数，可对数据进行额外加工
func WithAdapter(adapter Adapter) Option {
	return func(c *HandlerConfig) { c.Adapter = adapter }
}

// WithOmitFields 设置各动作的 Omit 黑名单字段
func WithOmitFields(f ActionFields) Option {
	return func(c *HandlerConfig) { c.OmitFields = f }
}

// WithSelectFields 设置各动作的 Select 白名单字段
func WithSelectFields(f ActionFields) Option {
	return func(c *HandlerConfig) { c.SelectFields = f }
}

// WithExtension 设置扩展参数解析函数
// 解析器返回值会被赋值给 service.Options.Extension
func WithExtension(resolve ExtensionResolver) Option {
	return func(c *HandlerConfig) { c.ExtensionResolver = resolve }
}

// WithPreloads 设置 GORM Preload 预加载关联
// 每项 Preload 的参数与 GORM Generics API Preload(association, query) 参数同步
func WithPreloads(p []repository.Preload) Option {
	return func(c *HandlerConfig) { c.Preloads = p }
}

// WithDataLimit 开启数据权限限制，Field 为空时默认使用 "admin_id"
func WithDataLimit(cfg DataLimitConfig) Option {
	return func(c *HandlerConfig) {
		if cfg.Field == "" {
			cfg.Field = "admin_id"
		}
		c.DataLimit = cfg
	}
}

// NewHandler 创建通用控制器实例，支持函数式选项传递配置
func NewHandler[T any](svc service.IService[T], opts ...Option) *Handler[T] {
	cfg := HandlerConfig{}
	for _, opt := range opts {
		opt(&cfg)
	}
	return &Handler[T]{svc: svc, cfg: cfg}
}

// Config 返回控制器配置，供嵌入子控制器读取
func (h *Handler[T]) Config() HandlerConfig {
	return h.cfg
}

// ApplyFilterWheres 执行 Adapter.FilterWheres 钩子，未配置时原样返回条件组
// 供泛型 List 与必须覆写 List 的自定义列表（如按日聚合的统计）共用同一入口，保证展开始终早于数据权限条件追加
func (h *Handler[T]) ApplyFilterWheres(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
	if h.cfg.Adapter.FilterWheres == nil {
		return groups, nil
	}
	return h.cfg.Adapter.FilterWheres(ctx, groups)
}

// Create 新增记录
func (h *Handler[T]) Create(c *gin.Context) {
	body, err := c.GetRawData()
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	var tri bindx.Tri[T]
	if err := bindx.ShouldBindTri(body, &tri); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	opts := h.BuildSerOpts(c, "Create", Request{})

	// 数据权限开启且允许自动填充时，将限制字段落为当前管理员 ID
	if h.cfg.DataLimit.Mode != DataLimitOff && h.cfg.DataLimit.AutoFill {
		if admin := middleware.GetAdmin(c); admin != nil {
			fillDataLimitField(&tri.Model, h.cfg.DataLimit.Field, admin.ID)
		}
	}

	if err := h.svc.Create(c.Request.Context(), &tri, opts); err != nil {
		httpx.Fail(c, httpx.WithMessage("create failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// Update 更新记录，更新数据直接用 map（tri.Map）而不是结构体（tri.Model）:
//   - 能区分"前端传 null（将清空字段）"与"未传（不做更新）"，结构体无法区分；
//   - 各层使用仓储的 Update 方法时，传 map 可实现所见即所得（结构体更新有默认赋零值和自动跳过零值机制）。
func (h *Handler[T]) Update(c *gin.Context) {
	pk := c.Param("pk")

	if err := h.checkDataLimitWrite(c, []string{pk}); err != nil {
		h.failDataLimit(c, err)
		return
	}

	body, err := c.GetRawData()
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	var tri bindx.Tri[T]
	if err := bindx.ShouldBindTri(body, &tri); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	opts := h.BuildSerOpts(c, "Update", Request{
		PrimaryKeyValue: pk,
	})

	if err := h.svc.Update(c.Request.Context(), &tri, opts); err != nil {
		httpx.Fail(c, httpx.WithMessage("update failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// List 获取数据列表
func (h *Handler[T]) List(c *gin.Context) {
	h.list(c, true)
}

// ListUnlimited 获取数据列表，但不应用数据权限收窄
// 供搜索专用下拉数据源等场景使用（如用户列表的查询条件源），其余逻辑与 List 完全一致
func (h *Handler[T]) ListUnlimited(c *gin.Context) {
	h.list(c, false)
}

// list 列表查询的共用实现，applyDataLimit 控制是否追加数据权限过滤
func (h *Handler[T]) list(c *gin.Context, applyDataLimit bool) {
	var req ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	opts := h.BuildSerOpts(c, "List", req.Request)

	// 筛选条件预处理（如树形筛选的子树展开），须在数据权限条件追加之前完成
	wheres, err := h.ApplyFilterWheres(c.Request.Context(), opts.Wheres)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("filter processing failed: "+err.Error()))
		return
	}
	opts.Wheres = wheres

	if applyDataLimit {
		if err := h.applyDataLimitFilter(c, &opts); err != nil {
			h.failDataLimit(c, err)
			return
		}
	}

	list, err := h.svc.List(c.Request.Context(), opts)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	total, err := h.svc.Count(c.Request.Context(), opts)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("count query failed: "+err.Error()))
		return
	}

	resp := gin.H{
		"list":  list,
		"total": total,
	}

	if h.cfg.Adapter.List != nil {
		adapted, err := h.cfg.Adapter.List(c.Request.Context(), list, opts)
		if err != nil {
			httpx.Fail(c, httpx.WithMessage("data adapter error: "+err.Error()))
			return
		}
		resp["list"] = adapted
	}

	// 全量汇总（跨分页），与列表同口径的查询条件由服务层聚合
	if h.cfg.Adapter.Summary != nil {
		summary, err := h.cfg.Adapter.Summary(c.Request.Context(), opts)
		if err != nil {
			httpx.Fail(c, httpx.WithMessage("summary query failed: "+err.Error()))
			return
		}
		resp["summary"] = summary
	}

	httpx.Success(c, httpx.WithData(resp))
}

// Get 获取单条记录，按主键查询
func (h *Handler[T]) Get(c *gin.Context) {
	opts := h.BuildSerOpts(c, "Get", Request{
		PrimaryKeyValue: c.Param("pk"),
	})
	if err := h.applyDataLimitFilter(c, &opts); err != nil {
		h.failDataLimit(c, err)
		return
	}

	entity, err := h.svc.Get(c.Request.Context(), opts)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("record not found"))
		return
	}

	resp := gin.H{
		"row": entity,
	}

	if h.cfg.Adapter.Get != nil {
		adapted, err := h.cfg.Adapter.Get(c.Request.Context(), entity, opts)
		if err != nil {
			httpx.Fail(c, httpx.WithMessage("data adapter error: "+err.Error()))
			return
		}
		resp["row"] = adapted
	}

	httpx.Success(c, httpx.WithData(resp))
}

// Delete 批量删除记录
func (h *Handler[T]) Delete(c *gin.Context) {
	var req DeleteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.checkDataLimitWrite(c, req.PrimaryKeyValues); err != nil {
		h.failDataLimit(c, err)
		return
	}

	if err := h.svc.Delete(c.Request.Context(), h.BuildSerOpts(c, "Delete", Request{
		PrimaryKeyValues: req.PrimaryKeyValues,
	})); err != nil {
		httpx.Fail(c, httpx.WithMessage("delete failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// Sort 拖动排序
func (h *Handler[T]) Sort(c *gin.Context) {
	var req SortRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	opts := h.BuildSerOpts(c, "Sort", req.Request)
	// 位移范围同样限定在可见数据内，避免拖拽时连带调整他人数据的权重
	if err := h.applyDataLimitFilter(c, &opts); err != nil {
		h.failDataLimit(c, err)
		return
	}
	if err := h.checkDataLimitWrite(c, []string{req.Move, req.Target}); err != nil {
		h.failDataLimit(c, err)
		return
	}

	if err := h.svc.Sort(c.Request.Context(), opts, req.Move, req.Target, req.Direction, req.Weigh); err != nil {
		httpx.Fail(c, httpx.WithMessage("reorder failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// BuildSerOpts 构建服务层选项数据
func (h *Handler[T]) BuildSerOpts(c *gin.Context, action string, opts Request) service.Options {
	serOpts := service.Options{
		Page:             opts.Page,
		Limit:            opts.Limit,
		SortField:        opts.Sort,
		SortOrder:        opts.Order,
		Wheres:           opts.Wheres,
		Selector:         opts.Selector,
		PrimaryKeyValue:  opts.PrimaryKeyValue,
		PrimaryKeyValues: opts.PrimaryKeyValues,
		OmitFields:       GetActionFields(action, h.cfg.OmitFields),
		SelectFields:     GetActionFields(action, h.cfg.SelectFields),
		Preloads:         h.cfg.Preloads,
	}

	// 解析自定义扩展数据
	if h.cfg.ExtensionResolver != nil {
		serOpts.Extension = h.cfg.ExtensionResolver(c)
	}
	return serOpts
}

// GetActionFields 获取一个操作方法的 Omit / Select 字段列表
// 不使用反射，不使用 map[string][]string，此处简单粗暴的 switch 就是最好的
func GetActionFields(action string, fields ActionFields) []string {
	switch action {
	case "Get":
		return fields.Get
	case "List":
		return fields.List
	case "Update":
		return fields.Update
	case "Create":
		return fields.Create
	default:
		return nil
	}
}
