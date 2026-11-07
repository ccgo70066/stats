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

// PromotionChannelHandler 推广渠道控制器
type PromotionChannelHandler struct {
	*handler.Handler[model.PromotionChannel]
	svc *svcPromotion.PromotionChannelService
}

// NewPromotionChannelHandler 创建推广渠道控制器实例
func NewPromotionChannelHandler(svc *svcPromotion.PromotionChannelService) *PromotionChannelHandler {
	h := &PromotionChannelHandler{svc: svc}
	h.Handler = handler.NewHandler[model.PromotionChannel](svc,
		handler.WithAdapter(handler.Adapter{
			// 筛选条件预处理：渠道挂在叶子业务员名下，选中部门节点（如官方推广业务部）时沿 pid 树
			// 展开为「自身与全部下级」，才能列出其下级业务员名下的渠道
			// 泛型 List 在数据权限条件追加之前调用本钩子：权限集合按账号绑定直取（公司账号非子树闭包），不可再下钻扩大可见范围
			FilterWheres: func(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
				return svcPromotion.ExpandPromoterWheres(ctx, "promoter_id", groups)
			},
			// 控制器层数据适配器：按 prefix_url 配置拼接渠道推广链接，供列表展示与复制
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
		// 数据权限（口径对齐用户列表）：超管看全部，业务员沿 promotion_promoter.pid 树看自身与下级，
		// 公司账号看公司名下全部业务员对接的渠道，未绑定推广体系的账号无可见数据；写操作额外校验目标行归属
		handler.WithDataLimit(handler.DataLimitConfig{
			Mode:         handler.DataLimitAuth,
			Field:        "promoter_id",
			AdminIDsFunc: svc.VisiblePromoterIDs,
			WriteChecker: svc.AssertChannelsVisible,
		}))
	return h
}

// RegisterRoutes 注册路由
func (h *PromotionChannelHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)

	// 渠道下拉数据源：仅登录验权，供权限受限账号在筛选项与表单下拉中取渠道选项（同样经数据权限收窄，并沿用业务员下钻展开）
	handler.RegisterDropdownRoute(h, group)

	// 设置渠道经验（独立权限节点 promotion/channel/set_score）
	group.POST("/set_score/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SetScore)

	// 渠道变动记录（独立权限节点 promotion/channel/balance_log、promotion/channel/score_log）
	// 挂在本控制器下，有渠道菜单权限的账号可单独获授，无需再授予日志菜单
	group.POST("/balance_log/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.BalanceLogs)
	group.POST("/score_log/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.ScoreLogs)

	// 渠道收款账号（独立权限节点 promotion/channel/payment）： GET 读取、POST 保存，均按渠道数据权限校验
	group.GET("/payment/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.Payments)
	group.POST("/payment/:pk", middleware.AdminAuth(), middleware.AdminPermission(), h.SavePayments)

	// 当前登录管理员绑定的推广公司与业务员：供前端新增/编辑渠道时锁定对应字段
	group.GET("/identity", middleware.AdminAuth(), h.GetMyIdentity)

	// 生成一个唯一渠道编码：供前端点击新增时自动展示（提交时后端仍会判重兜底）
	group.GET("/generate_code", middleware.AdminAuth(), h.GenerateCode)
}

// BalanceLogs 指定渠道的收益变动记录
func (h *PromotionChannelHandler) BalanceLogs(c *gin.Context) {
	opts, adminID, ok := h.bindLogListRequest(c)
	if !ok {
		return
	}

	list, total, err := h.svc.BalanceLogs(c.Request.Context(), c.Param("pk"), opts, adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	respondChannelLogs(c, list, total)
}

// ScoreLogs 指定渠道的积分变动记录
func (h *PromotionChannelHandler) ScoreLogs(c *gin.Context) {
	opts, adminID, ok := h.bindLogListRequest(c)
	if !ok {
		return
	}

	list, total, err := h.svc.ScoreLogs(c.Request.Context(), c.Param("pk"), opts, adminID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	respondChannelLogs(c, list, total)
}

// bindLogListRequest 变动记录列表的共用入参解析
// 服务层选项取自本控制器的配置，预加载由服务按记录模型重新指定
func (h *PromotionChannelHandler) bindLogListRequest(c *gin.Context) (service.Options, uint, bool) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return service.Options{}, 0, false
	}

	var req handler.ListRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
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

// Payments 指定渠道的收款账号（银行卡 / 钱包各最多一条）
func (h *PromotionChannelHandler) Payments(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	list, err := h.svc.ChannelPayments(c.Request.Context(), c.Param("pk"), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{"list": list}))
}

// SavePayments 保存指定渠道的收款账号
func (h *PromotionChannelHandler) SavePayments(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	var req dto.ChannelPaymentSaveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	if err := h.svc.SaveChannelPayments(c.Request.Context(), c.Param("pk"), req, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("保存失败: "+err.Error()))
		return
	}

	httpx.Success(c)
}

// GetMyIdentity 返回当前登录管理员绑定的公司与业务员 ID
// 超管或未绑定推广体系的管理员返回全 0，前端据此不锁定公司、业务员字段
func (h *PromotionChannelHandler) GetMyIdentity(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	identity, err := h.svc.MyIdentity(c.Request.Context(), admin.ID)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("查询失败: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(identity))
}

// GenerateCode 生成并返回一个当前唯一的渠道编码，供前端新增表单自动展示
func (h *PromotionChannelHandler) GenerateCode(c *gin.Context) {
	code, err := h.svc.GenerateCode(c.Request.Context())
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("生成渠道编码失败: "+err.Error()))
		return
	}

	httpx.Success(c, httpx.WithData(gin.H{"code": code}))
}

// SetScore 设置渠道经验: 以所选等级的充值门槛覆盖渠道经验并重算等级，变更原因记入积分变动日志
func (h *PromotionChannelHandler) SetScore(c *gin.Context) {
	admin := middleware.GetAdmin(c)
	if admin == nil {
		httpx.Fail(c, httpx.WithCode(http.StatusUnauthorized), httpx.WithMessage("未登录"))
		return
	}

	var req dto.ChannelSetScoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.WithMessage("参数错误: "+err.Error()))
		return
	}

	if err := h.svc.SetScore(c.Request.Context(), c.Param("pk"), req.LevelID, req.Memo, admin.ID); err != nil {
		httpx.Fail(c, httpx.WithMessage("设置失败: "+err.Error()))
		return
	}

	httpx.Success(c)
}
