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

// StatsAnchorHandler 推广后台主播统计控制器：主播侧口径（anchorRowCond），只读 + CSV 导出
type StatsAnchorHandler struct {
	*handler.Handler[biz.StatUserDaily]
	svc        *svcStats.AnchorReportService
	channelSvc *svcPromotion.PromotionChannelService
}

// NewStatsAnchorHandler 创建主播统计控制器实例
func NewStatsAnchorHandler(svc *svcStats.AnchorReportService, channelSvc *svcPromotion.PromotionChannelService) *StatsAnchorHandler {
	h := &StatsAnchorHandler{svc: svc, channelSvc: channelSvc}
	h.Handler = handler.NewHandler[biz.StatUserDaily](svc)
	return h
}

// List 主播×日明细行：服务层 DB 分页 + 截至当日累计补充，summary 为区间总计
func (h *StatsAnchorHandler) List(c *gin.Context) {
	f, shortCircuited, ok := bindReportFilter(c, h.Handler, h.channelSvc, false)
	if !ok {
		return
	}
	if shortCircuited {
		httpx.Success(c, httpx.WithData(gin.H{"list": []svcStats.AnchorReportRow{}, "total": 0, "summary": nil}))
		return
	}
	rows, total, summary, err := h.svc.AnchorList(c.Request.Context(), f)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": rows, "total": total, "summary": summary}))
}

// Export CSV 导出（全量主播行 + 总计行）
func (h *StatsAnchorHandler) Export(c *gin.Context) {
	f, shortCircuited, ok := bindReportFilter(c, h.Handler, h.channelSvc, true)
	if !ok {
		return
	}
	var rows []svcStats.AnchorReportRow
	var summary *svcStats.AnchorReportRow
	if !shortCircuited {
		var err error
		rows, _, summary, err = h.svc.AnchorList(c.Request.Context(), f)
		if err != nil {
			httpx.Fail(c, httpx.WithMessage("export failed: "+err.Error()))
			return
		}
	}
	titles := []string{"日期", "用户ID", "用户信息", "注册时间", "主播身份获取", "主播身份授予操作人", "今日充值", "主播消费统计",
		"主播库存", "主播提货", "主播退回金额", "今日新增下级用户", "直接邀请", "间接邀请", "今日下级用户充值",
		"下级用户总数", "直接邀请用户数量", "间接邀请用户数量", "下级用户总充值", "今日下级受益", "下级总收益", "直接收益", "间接受益"}
	data := make([][]string, 0, len(rows)+1)
	for i := range rows {
		data = append(data, anchorCSVRow(&rows[i]))
	}
	if summary != nil {
		data = append(data, anchorCSVRow(summary))
	}
	writeReportCSV(c, "anchor_report", titles, data)
}

func anchorCSVRow(r *svcStats.AnchorReportRow) []string {
	idText := csvNum(r.UserID)
	if r.UserID <= 0 {
		idText = ""
	}
	date := r.Date
	if r.UserID <= 0 {
		date = ""
	}
	return []string{date, idText, r.Nickname, r.JoinTime, r.AnchorTime, r.AnchorAdminName,
		csvNum(r.AnchorInflow), csvNum(r.ConsumeTotal), csvOpt(r.InventoryEnd), csvNum(r.PickupAmount), csvNum(r.ReturnAmount),
		csvNum(r.SubUserCount), csvNum(r.SubDirectNew), csvNum(r.SubIndirectNew), csvNum(r.SubRechargeAmount),
		csvNum(r.SubTotalCount), csvNum(r.SubTotalDirect), csvNum(r.SubTotalIndirect), csvNum(r.SubRechargeCum),
		csvNum(r.RewardToday), csvNum(r.RewardCum), csvNum(r.RewardDirectCum), csvNum(r.RewardIndirectCum)}
}

// RegisterRoutes 注册路由（列表 + 导出，不提供增删改）
func (h *StatsAnchorHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
	group.POST("/export", middleware.AdminAuth(), middleware.AdminPermission(), h.Export)
}
