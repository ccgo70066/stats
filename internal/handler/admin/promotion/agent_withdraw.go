package promotion

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// PromotionAgentWithdrawHandler 代理收益提现控制器：提现单列表 + 后台代操作新增 + 状态审核
// 提现单由后台管理员代代理发起，不提供通用增删改，只有新增 / 通过 / 驳回 / 重发到账
type PromotionAgentWithdrawHandler struct {
	*handler.Handler[model.PromotionAgentWithdraw]
	svc *svcPromotion.PromotionAgentWithdrawService
}

// NewPromotionAgentWithdrawHandler 创建代理收益提现控制器实例
// 数据权限沿用业务员口径（超管不受限，业务员账号只看自身，业务部门看自身与下级，公司账号看名下业务部门全部代理），
// 代理归属于业务库且无 channel 外键，改以单内的代理标识快照（即申请时的业务员编码）判定，与展示口径同源
func NewPromotionAgentWithdrawHandler(svc *svcPromotion.PromotionAgentWithdrawService, channelSvc *svcPromotion.PromotionChannelService) *PromotionAgentWithdrawHandler {
	h := &PromotionAgentWithdrawHandler{svc: svc}
	h.Handler = handler.NewHandler[model.PromotionAgentWithdraw](svc,
		handler.WithPreloads([]repository.Preload{
			// 只预加载审核人；公司 / 业务部门 / 代理名称均取单内快照列，
			// 避免展示走实时关联、数据权限走快照造成同一行两套归属口径
			{Association: "Admin"},
			// 代理用户ID（promotion_agent.user_id）供列表展示与搜索，属于代理与业务库的实时绑定关系，
			// 不入快照列；限定 Select 只取主键与 user_id，避免把余额 / 收益等敏感字段随列表外抛
			{
				Association: "PromotionAgent",
				Query: func(b gorm.PreloadBuilder) error {
					b.Select("id", "user_id")
					return nil
				},
			},
		}),
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:            handler.DataLimitAuth,
			Field:           "agent_name",
			AdminValuesFunc: channelSvc.VisibleChannelCodes,
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionAgentWithdrawHandler) RegisterRoutes(group *gin.RouterGroup) {
	// 提现单列表（权限节点 promotion/agentwithdraw/read）
	handler.RegisterListRoute(h, group)

	// 后台代代理新增提现（权限节点 promotion/agentwithdraw/add）
	group.POST("/add", middleware.AdminAuth(), middleware.AdminPermission(), h.Create)

	// 审核提现单（权限节点 promotion/agentwithdraw/audit）：资金动作仅限被授予审核节点的账号
	group.POST("/audit/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Audit)

	// 代操作辅助读取：提现须知、平台币目标用户检索，仅供新增表单使用，
	// 可见性已在服务层按代理数据权限校验，此处只需登录态、不再单独设权限节点
	group.GET("/rule/:pk", middleware.AdminAuth(), h.Rule)
	group.POST("/coin_users", middleware.AdminAuth(), h.SearchCoinUsers)
}

// Create 后台代代理发起收益提现
func (h *PromotionAgentWithdrawHandler) Create(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	var req dto.AgentWithdrawCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.Apply(c.Request.Context(), req, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("withdrawal failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// Audit 审核提现单：通过并执行到账 / 驳回并退回冻结金额 / 重发平台币到账
func (h *PromotionAgentWithdrawHandler) Audit(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	var req dto.WithdrawAuditRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	// 目标单可见性由服务在动作前校验，与列表的数据权限口径完全一致
	if err := h.svc.Audit(c.Request.Context(), c.Param("pk"), req, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("review failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// Rule 指定代理的提现须知（余额 / 限额 / 免审核额度 / 收款账号 / 绑定用户），供新增表单展示
func (h *PromotionAgentWithdrawHandler) Rule(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	rule, err := h.svc.Rule(c.Request.Context(), c.Param("pk"), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(rule))
}

// SearchCoinUsers 平台币提现的目标用户检索
func (h *PromotionAgentWithdrawHandler) SearchCoinUsers(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	var req dto.WithdrawUserSearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	list, err := h.svc.SearchCoinUsers(c.Request.Context(), req.Keyword)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{"list": list}))
}
