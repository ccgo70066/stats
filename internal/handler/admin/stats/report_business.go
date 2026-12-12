package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/gin-gonic/gin"
)

// StatsBusinessHandler 推广后台经营日报控制器：按日聚合业务库统计宽表，只读 + CSV 导出
type StatsBusinessHandler struct {
	*handler.Handler[biz.StatUserDaily]
	svc        *svcStats.BusinessReportService
	channelSvc *svcPromotion.PromotionChannelService
}

// NewStatsBusinessHandler 创建经营日报控制器实例
func NewStatsBusinessHandler(svc *svcStats.BusinessReportService, channelSvc *svcPromotion.PromotionChannelService) *StatsBusinessHandler {
	h := &StatsBusinessHandler{svc: svc, channelSvc: channelSvc}
	h.Handler = handler.NewHandler(svc)
	return h
}

// List 按日行分页列表，summary 为区间总计（人数按日累计、快照取末日）
func (h *StatsBusinessHandler) List(c *gin.Context) {
	f, shortCircuited, ok := bindReportFilter(c, h.Handler, h.channelSvc, false)
	if !ok {
		return
	}
	if shortCircuited {
		httpx.Success(c, httpx.WithData(gin.H{"list": []svcStats.BusinessDailyRow{}, "total": 0, "summary": nil}))
		return
	}
	rows, total, summary, err := h.svc.DailyList(c.Request.Context(), f)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": rows, "total": total, "summary": summary}))
}

// Export CSV 导出（不分页，含总计行）
func (h *StatsBusinessHandler) Export(c *gin.Context) {
	f, shortCircuited, ok := bindReportFilter(c, h.Handler, h.channelSvc, true)
	if !ok {
		return
	}
	var rows []svcStats.BusinessDailyRow
	var summary *svcStats.BusinessDailyRow
	if !shortCircuited {
		var err error
		rows, summary, err = h.svc.Export(c.Request.Context(), f)
		if err != nil {
			httpx.Fail(c, httpx.WithMessage("export failed: "+err.Error()))
			return
		}
	}
	titles := []string{"时间", "新增注册用户数", "今日新增付费", "完牌率%", "付费率%", "日活跃用户数", "今日充值用户",
		"充值金额", "数字币充值", "信用卡充值", "饰品充值", "后台充值金额", "用户余额", "用户库存", "用户提货金额"}
	data := make([][]string, 0, len(rows)+1)
	for _, r := range rows {
		data = append(data, []string{r.Date, csvNum(r.NewUsers), csvNum(r.NewPaid), csvOpt(r.CompleteRate), csvOpt(r.PayRate),
			csvNum(r.ActiveUsers), csvNum(r.RechargeUsers), csvNum(r.RechargeAmount), csvNum(r.RechargeCoin), csvNum(r.RechargeCard),
			csvNum(r.RechargeSkin), csvNum(r.RechargeAdmin), csvOpt(r.BalanceEnd), csvOpt(r.InventoryEnd), csvNum(r.PickupAmount)})
	}
	if summary != nil {
		data = append(data, []string{"总计", csvNum(summary.NewUsers), csvNum(summary.NewPaid), csvOpt(summary.CompleteRate), csvOpt(summary.PayRate),
			csvNum(summary.ActiveUsers), csvNum(summary.RechargeUsers), csvNum(summary.RechargeAmount), csvNum(summary.RechargeCoin), csvNum(summary.RechargeCard),
			csvNum(summary.RechargeSkin), csvNum(summary.RechargeAdmin), csvOpt(summary.BalanceEnd), csvOpt(summary.InventoryEnd), csvNum(summary.PickupAmount)})
	}
	writeReportCSV(c, "business_daily", titles, data)
}

// RegisterRoutes 注册路由（列表 + 导出，不提供增删改）
func (h *StatsBusinessHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
	group.POST("/export", middleware.AdminAuth(), middleware.AdminPermission(), h.Export)
}
