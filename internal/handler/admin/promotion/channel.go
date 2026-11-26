package promotion

import (
	"context"
	"net/http"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"github.com/gin-gonic/gin"
)

// PromotionChannelHandler 业务员控制器
type PromotionChannelHandler struct {
	*handler.Handler[model.PromotionChannel]
	svc *svcPromotion.PromotionChannelService
}

// NewPromotionChannelHandler 创建业务员控制器实例
func NewPromotionChannelHandler(svc *svcPromotion.PromotionChannelService) *PromotionChannelHandler {
	h := &PromotionChannelHandler{svc: svc}
	h.Handler = handler.NewHandler[model.PromotionChannel](svc,
		handler.WithAdapter(handler.Adapter{
			// 筛选条件预处理：业务员挂在叶子业务部门名下，选中部门节点（如官方推广业务部）时沿 pid 树
			// 展开为「自身与全部下级」，才能列出其下级业务部门名下的业务员
			// 泛型 List 在数据权限条件追加之前调用本钩子：权限集合按账号绑定直取（公司账号非子树闭包），不可再下钻扩大可见范围
			FilterWheres: func(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
				return svcPromotion.ExpandPromoterWheres(ctx, "promoter_id", groups)
			},
			// 控制器层数据适配器：按 prefix_url 配置拼接业务员推广链接，供列表展示与复制
			List: func(ctx context.Context, data any, opts service.Options) (any, error) {
				channels, ok := data.([]model.PromotionChannel)
				if !ok {
					return data, nil
				}

				prefix, err := svc.ChannelLinkPrefix(ctx)
				if err != nil {
					return nil, err
				}
				if prefix == "" {
					return channels, nil
				}
				for i := range channels {
					code := strings.TrimSpace(util.FromPtr(channels[i].Code))
					if code == "" {
						continue
					}
					// 直接与配置前缀拼接，分隔符（如结尾的 / 或 ?code=）由配置自行携带
					channels[i].LinkURL = prefix + code
				}
				return channels, nil
			},
		}),
		handler.WithPreloads([]repository.Preload{
			{Association: "PromotionCompany"},
			{Association: "PromotionPromoter"},
			{Association: "Admin"},
		}),
		handler.WithOmitFields(handler.ActionFields{
			Update: []string{"id", "link_url", "admin", "promotion_company", "promotion_promoter"},
		}),
		// 数据权限（口径对齐用户列表）：超管看全部，业务员账号只看自身名下，业务部门沿 promotion_promoter.pid 树看自身与下级，
		// 公司账号看公司名下全部业务部门对接的业务员，未绑定推广体系的账号无可见数据；写操作额外校验目标行归属
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "id",
			AdminIDsFunc: svc.VisibleChannelIDs,
			WriteChecker: svc.AssertChannelsVisible,
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionChannelHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)

	// 业务员下拉数据源：仅登录验权，供权限受限账号在筛选项与表单下拉中取业务员选项（同样经数据权限收窄，并沿用业务部门下钻展开）
	handler.RegisterDropdownRoute(h, group)

	// 用户列表搜索专用业务员下拉：仅登录验权，不做数据权限收窄（用户列表已放开全量，搜索选项同步放开），
	// 其他页面的 /options 仍按账号可见范围收敛
	group.POST("/search_options", middleware.AdminAuth(), h.ListUnlimited)

	// 设置业务员经验（独立权限节点 promotion/channel/set_score）
	group.POST("/set_score/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SetScore)

	// 业务员变动记录（独立权限节点 promotion/channel/balance_log、promotion/channel/score_log）
	// 挂在本控制器下，有业务员菜单权限的账号可单独获授，无需再授予日志菜单
	group.POST("/balance_log/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.BalanceLogs)
	group.POST("/score_log/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.ScoreLogs)

	// 业务员收款账号（独立权限节点 promotion/channel/payment）： GET 读取、POST 保存，均按业务员数据权限校验
	group.GET("/payment/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Payments)
	group.POST("/payment/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SavePayments)

	// 当前登录管理员绑定的推广公司与业务部门：供前端新增/编辑业务员时锁定对应字段
	group.GET("/identity", middleware.AdminAuth(), h.GetMyIdentity)
}

// BalanceLogs 指定业务员的收益变动记录
func (h *PromotionChannelHandler) BalanceLogs(c *gin.Context) {
	opts, adminID, ok := h.bindLogListRequest(c)
	if !ok {
		return
	}

	list, total, err := h.svc.BalanceLogs(c.Request.Context(), c.Param("pk"), opts, adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	respondChannelLogs(c, list, total)
}

// ScoreLogs 指定业务员的积分变动记录
func (h *PromotionChannelHandler) ScoreLogs(c *gin.Context) {
	opts, adminID, ok := h.bindLogListRequest(c)
	if !ok {
		return
	}

	list, total, err := h.svc.ScoreLogs(c.Request.Context(), c.Param("pk"), opts, adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	respondChannelLogs(c, list, total)
}

// bindLogListRequest 变动记录列表的共用入参解析
// 服务层选项取自本控制器的配置，预加载由服务按记录模型重新指定
func (h *PromotionChannelHandler) bindLogListRequest(c *gin.Context) (service.Options, uint, bool) {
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

// respondChannelLogs 变动记录的统一响应体，与日志控制器的列表结构保持一致
func respondChannelLogs(c *gin.Context, list any, total int64) {
	httpx.Success(c, httpx.WithData(gin.H{
		"list":  list,
		"total": total,
	}))
}

// Payments 指定业务员的收款账号（银行卡 / 钱包各最多一条）
func (h *PromotionChannelHandler) Payments(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	list, err := h.svc.ChannelPayments(c.Request.Context(), c.Param("pk"), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{"list": list}))
}

// SavePayments 保存指定业务员的收款账号
func (h *PromotionChannelHandler) SavePayments(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	var req dto.ChannelPaymentSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("invalid parameters: "+err.Error()))
		return
	}

	if err := h.svc.SaveChannelPayments(c.Request.Context(), c.Param("pk"), req, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("save failed: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// GetMyIdentity 返回当前登录管理员绑定的公司与业务部门 ID
// 超管或未绑定推广体系的管理员返回全 0，前端据此不锁定公司、业务部门字段
func (h *PromotionChannelHandler) GetMyIdentity(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	identity, err := h.svc.MyIdentity(c.Request.Context(), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(identity))
}

// SetScore 设置业务员经验: 以所选等级的充值门槛覆盖业务员经验并重算等级，变更原因记入积分变动日志
func (h *PromotionChannelHandler) SetScore(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("not logged in"))
		return
	}

	var req dto.ChannelSetScoreRequest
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
