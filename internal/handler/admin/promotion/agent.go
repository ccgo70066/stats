package promotion

import (
	"context"
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
)

// PromotionAgentHandler 推广代理控制器
type PromotionAgentHandler struct {
	*handler.Handler[model.PromotionAgent]
	svc *svcPromotion.PromotionAgentService
}

// NewPromotionAgentHandler 创建推广代理控制器实例
func NewPromotionAgentHandler(svc *svcPromotion.PromotionAgentService) *PromotionAgentHandler {
	h := &PromotionAgentHandler{svc: svc}
	h.Handler = handler.NewHandler[model.PromotionAgent](svc,
		handler.WithAdapter(handler.Adapter{
			// 筛选条件预处理：代理仅以 code 归属业务员，自身 company_id/promoter_id 列恒为 0；
			// 把公司 / 业务部门级联筛选改写为「code IN (归属业务员编码集合)」（业务部门先沿 pid 树下钻展开），
			// 否则按代理空列筛选必然查不到数据；泛型 List 在数据权限条件追加之前调用本钩子
			FilterWheres: func(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
				return svcPromotion.ExpandAgentCascadeWheres(ctx, groups)
			},
			// 列表加工：代理绑定用户在业务库，跨库无法 join，按本页 user_id 批量补出用户昵称
			List: func(ctx context.Context, data any, opts service.Options) (any, error) {
				agents, ok := data.([]model.PromotionAgent)
				if !ok {
					return data, nil
				}
				if err := svc.FillUserNicknames(ctx, agents); err != nil {
					return nil, err
				}
				return agents, nil
			},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id"},
		}),
		// 预加载归属信息：代理无 channel 外键，统一以 code 关联到业务员（PromotionChannel），
		// 再沿业务员的 company_id/promoter_id 嵌套预加载所属公司与业务部门，保证列表展示的公司/部门/业务员均来自 code 关联链
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionChannel"},
			{Association: "PromotionChannel.PromotionCompany"},
			{Association: "PromotionChannel.PromotionPromoter"},
			{Association: "AddAdmin"},
		}),
		// 数据权限（口径对齐代理统计）：代理以 code 列（即业务员编码）归属，超管不受限，
		// 业务员只看自身、业务部门看自身与下级、公司看名下业务部门，其余账号零可见；写操作额外校验目标行归属
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:            handler.DataLimitAuth,
			Field:           "code",
			AdminValuesFunc: svc.VisibleChannelCodes,
			WriteChecker:    svc.AssertAgentsVisible,
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionAgentHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)

	// 下拉选项数据源（只验登录不验节点）：供收益提现等跨模块表单选代理，口径对齐业务员
	handler.RegisterDropdownRoute(h, group)

	// 设置代理经验（独立权限节点 promotion/agent/set_score），口径对齐业务员
	group.POST("/set_score/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SetScore)

	// 将用户添加为代理（独立权限节点 promotion/agent/add_user）：选择用户与目标业务员，同步变更用户身份
	group.POST("/add_user", middleware.AdminAuth(), middleware.AdminPermission(), h.AddUser)

	// 代理变动记录（独立权限节点 promotion/agent/balance_log、promotion/agent/score_log）
	// 挂在本控制器下，有代理菜单权限的账号可单独获授，无需再授予日志菜单
	group.POST("/balance_log/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.BalanceLogs)
	group.POST("/score_log/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.ScoreLogs)

	// 代理收款账号（独立权限节点 promotion/agent/payment）：GET 读取、POST 保存，均按代理数据权限校验
	group.GET("/payment/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Payments)
	group.POST("/payment/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SavePayments)
}

// SetScore 设置代理经验: 以所选等级的充值门槛覆盖代理经验并重算等级，变更原因记入积分变动日志
func (h *PromotionAgentHandler) SetScore(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	var req dto.AgentSetScoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.SetScore(c.Request.Context(), c.Param("pk"), req.LevelID, req.Memo, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("set failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// AddUser 将用户添加为代理: 以所选业务员名义创建代理记录，并同步变更用户的代理身份、
// 可选的主播身份与所属业务员，服务层校验目标业务员与用户当前归属均在数据权限内
func (h *PromotionAgentHandler) AddUser(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	var req dto.AgentAddUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.AddUser(c.Request.Context(), req, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("add failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// BalanceLogs 指定代理的收益变动记录
func (h *PromotionAgentHandler) BalanceLogs(c *gin.Context) {
	opts, adminID, ok := h.bindLogListRequest(c)
	if !ok {
		return
	}

	list, total, err := h.svc.BalanceLogs(c.Request.Context(), c.Param("pk"), opts, adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	respondAgentLogs(c, list, total)
}

// ScoreLogs 指定代理的积分变动记录
func (h *PromotionAgentHandler) ScoreLogs(c *gin.Context) {
	opts, adminID, ok := h.bindLogListRequest(c)
	if !ok {
		return
	}

	list, total, err := h.svc.ScoreLogs(c.Request.Context(), c.Param("pk"), opts, adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	respondAgentLogs(c, list, total)
}

// bindLogListRequest 变动记录列表的共用入参解析
// 服务层选项取自本控制器的配置，预加载由服务按记录模型重新指定
func (h *PromotionAgentHandler) bindLogListRequest(c *gin.Context) (service.Options, uint, bool) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return service.Options{}, 0, false
	}

	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return service.Options{}, 0, false
	}

	return h.BuildSerOpts(c, "List", req.Request), admin.ID, true
}

// respondAgentLogs 变动记录的统一响应体，与业务员变动记录结构保持一致
func respondAgentLogs(c *gin.Context, list any, total int64) {
	httpx.Success(c, httpx.WithData(gin.H{
		"list":  list,
		"total": total,
	}))
}

// Payments 指定代理的收款账号（银行卡 / 钱包各最多一条）
func (h *PromotionAgentHandler) Payments(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	list, err := h.svc.AgentPayments(c.Request.Context(), c.Param("pk"), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{"list": list}))
}

// SavePayments 保存指定代理的收款账号
func (h *PromotionAgentHandler) SavePayments(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	var req dto.AgentPaymentSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.SaveAgentPayments(c.Request.Context(), c.Param("pk"), req, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("save failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}
