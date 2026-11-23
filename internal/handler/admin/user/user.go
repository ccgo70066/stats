package user

import (
	"net/http"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	svcUser "github.com/ai-go-hub/ai-go-admin/internal/service/admin/user"

	"github.com/gin-gonic/gin"
)

// Handler 业务用户控制器
// 用户数据位于外部业务库，仅提供列表、主播设置、修改所属业务员、奖惩、封禁、资金明细这些自定义动作，
// 不注册泛型基类的增删改查路由（嵌入基类仅为遵循分层约定并复用其选项构建等能力）
type Handler struct {
	*handler.Handler[biz.User]
	svc *svcUser.Service
}

// NewHandler 创建业务用户控制器实例
func NewHandler(svc *svcUser.Service) *Handler {
	h := &Handler{svc: svc}
	h.Handler = handler.NewHandler[biz.User](svc)
	return h
}

// RegisterRoutes 注册路由
func (h *Handler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/list", middleware.AdminAuth(), middleware.AdminPermission(), h.List)
	// 用户下拉数据源：仅登录验权，供促销码等模块在表单中选择所属用户（同样经数据权限收窄）
	group.POST("/options", middleware.AdminAuth(), h.List)
	group.POST("/set_anchor/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SetAnchor)
	// 修改用户所属业务员（独立权限节点 user/update_channel）
	group.POST("/update_channel/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.UpdateChannel)
	group.POST("/reward/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Reward)
	group.POST("/punish/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Punish)
	group.POST("/ban/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Ban)
	group.POST("/fundlog/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.FundLogs)
}

// List 用户列表（按数据权限限定可见范围）
func (h *Handler) List(c *gin.Context) {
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

// SetAnchor 设置主播身份并调整主播功能权限（已是主播的用户仅调整权限）
func (h *Handler) SetAnchor(c *gin.Context) {
	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	var req dto.UserSetAnchorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.SetAnchor(c.Request.Context(), c.Param("pk"), req.Powers, adminID); err != nil {
		httpx.Fail(c, httpx.WithMessage("set failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// UpdateChannel 修改用户所属业务员
// 业务员以主库业务员 ID 提交，服务层解析为业务员编码后写入业务库，并校验源用户与目标业务员均在数据权限内；
// 另可附带目标代理 ID，服务层校验代理启用且归属所选业务员后同步改绑用户自身的 agent_id
func (h *Handler) UpdateChannel(c *gin.Context) {
	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	var req dto.UserUpdateChannelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.UpdateChannel(c.Request.Context(), c.Param("pk"), req, adminID); err != nil {
		httpx.Fail(c, httpx.WithMessage("modify failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// Reward 奖励用户（增加余额并写入资金明细），请求携带后台充值类型时改为只生成充值订单并发队列
// 后台充值与奖励共用本接口（同受 user/reward 节点控制），未识别的操作类型按奖励处理
func (h *Handler) Reward(c *gin.Context) {
	h.adjustBalance(c, func(req dto.UserBalanceRequest) int {
		if req.Type == dto.BalanceOpRecharge {
			return dto.BalanceOpRecharge
		}
		return dto.BalanceOpReward
	})
}

// Punish 惩罚用户（扣减余额并写入资金明细）
func (h *Handler) Punish(c *gin.Context) {
	h.adjustBalance(c, func(dto.UserBalanceRequest) int { return dto.BalanceOpPunish })
}

// Ban 封禁 / 解封用户
func (h *Handler) Ban(c *gin.Context) {
	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	var req dto.UserBanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.SetBan(c.Request.Context(), c.Param("pk"), req.Banned, adminID); err != nil {
		httpx.Fail(c, httpx.WithMessage("operation failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// FundLogs 用户资金明细列表
func (h *Handler) FundLogs(c *gin.Context) {
	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	list, total, err := h.svc.FundLogs(c.Request.Context(), c.Param("pk"), h.BuildSerOpts(c, "List", req.Request), adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{
		"list":  list,
		"total": total,
	}))
}

// adjustBalance 奖惩共用流程，resolveOp 由调用方依据请求体决定操作类型（金额方向，或转为后台充值）
func (h *Handler) adjustBalance(c *gin.Context, resolveOp func(dto.UserBalanceRequest) int) {
	adminID, ok := h.currentAdmin(c)
	if !ok {
		return
	}

	var req dto.UserBalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.AdjustBalance(c.Request.Context(), c.Param("pk"), req, resolveOp(req), adminID); err != nil {
		httpx.Fail(c, httpx.WithMessage("operation failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// currentAdmin 获取当前登录管理员 ID，未登录时直接响应并返回 false
func (h *Handler) currentAdmin(c *gin.Context) (uint, bool) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return 0, false
	}
	return admin.ID, true
}
