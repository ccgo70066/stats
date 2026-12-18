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

// StatsAgentDailyHandler 推广后台代理统计控制器：业务库代理每日事实表的代理×日明细，只读 + CSV 导出
// 口径复刻运营后台统计 v6 代理统计页（statistics/stat/Agent），列序与导出列保持一致
type StatsAgentDailyHandler struct {
	*handler.Handler[biz.StatAgentDaily]
	svc        *svcStats.AgentDailyReportService
	channelSvc *svcPromotion.PromotionChannelService
}

// NewStatsAgentDailyHandler 创建代理统计控制器实例
func NewStatsAgentDailyHandler(svc *svcStats.AgentDailyReportService, channelSvc *svcPromotion.PromotionChannelService) *StatsAgentDailyHandler {
	h := &StatsAgentDailyHandler{svc: svc, channelSvc: channelSvc}
	h.Handler = handler.NewHandler[biz.StatAgentDaily](svc)
	return h
}

// List 代理×日明细行分页，summary 为筛选区间总计（增量列求和、累计与快照列取各代理末日值）
func (h *StatsAgentDailyHandler) List(c *gin.Context) {
	f, shortCircuited, ok := bindReportFilter(c, h.Handler, h.channelSvc, false)
	if !ok {
		return
	}
	if shortCircuited {
		httpx.Success(c, httpx.WithData(gin.H{"list": []svcStats.AgentDailyRow{}, "total": 0, "summary": nil}))
		return
	}
	rows, total, summary, err := h.svc.AgentList(c.Request.Context(), f)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": rows, "total": total, "summary": summary}))
}

// Export CSV 导出（不分页，含总计行）
func (h *StatsAgentDailyHandler) Export(c *gin.Context) {
	f, shortCircuited, ok := bindReportFilter(c, h.Handler, h.channelSvc, true)
	if !ok {
		return
	}
	var rows []svcStats.AgentDailyRow
	var summary *svcStats.AgentDailyRow
	if !shortCircuited {
		var err error
		rows, _, summary, err = h.svc.AgentList(c.Request.Context(), f)
		if err != nil {
			httpx.Fail(c, httpx.WithMessage("export failed: "+err.Error()))
			return
		}
	}
	titles := []string{"用户ID", "用户信息", "注册时间", "日期", "今日充值", "代理消费统计", "代理库存", "代理提货",
		"代理退回金额", "今日新增下级用户", "今日下级用户充值", "下级用户总数", "下级用户总充值", "下级用户后台充值",
		"今日下级受益", "下级总收益"}
	data := make([][]string, 0, len(rows)+1)
	for i := range rows {
		data = append(data, agentDailyCSVRow(&rows[i]))
	}
	if summary != nil {
		row := agentDailyCSVRow(summary)
		row[1] = "总计"
		data = append(data, row)
	}
	writeReportCSV(c, "agent_daily", titles, data)
}

// agentDailyCSVRow 单行导出值，列序与 titles 对应；空 ID 与 null 快照留空
func agentDailyCSVRow(r *svcStats.AgentDailyRow) []string {
	userID := ""
	if r.UserID > 0 {
		userID = csvNum(r.UserID)
	}
	return []string{userID, r.Nickname, r.JoinTime, r.Date, csvNum(r.RechargeTotal), csvNum(r.ConsumeTotal),
		csvOpt(r.InventoryEnd), csvNum(r.PickupAmount), csvNum(r.ReturnAmount), csvNum(r.SubUserCount),
		csvNum(r.SubRecharge), csvNum(r.SubTotalCount), csvNum(r.SubRechargeCum), csvNum(r.SubAdminCum),
		csvNum(r.RewardToday), csvNum(r.RewardCum)}
}

// RegisterRoutes 注册路由（列表 + 导出，不提供增删改）
func (h *StatsAgentDailyHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
	group.POST("/export", middleware.AdminAuth(), middleware.AdminPermission(), h.Export)
}
