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

// StatsUserReportHandler 推广后台用户统计控制器：按用户聚合统计宽表，只统计普通用户（剔主播与代理），只读 + CSV 导出
type StatsUserReportHandler struct {
	*handler.Handler[biz.StatUserDaily]
	svc        *svcStats.UserReportService
	channelSvc *svcPromotion.PromotionChannelService
}

// NewStatsUserReportHandler 创建用户统计控制器实例
func NewStatsUserReportHandler(svc *svcStats.UserReportService, channelSvc *svcPromotion.PromotionChannelService) *StatsUserReportHandler {
	h := &StatsUserReportHandler{svc: svc, channelSvc: channelSvc}
	h.Handler = handler.NewHandler[biz.StatUserDaily](svc)
	return h
}

// List 用户行分页列表，summary 为命中用户的跨用户总计
func (h *StatsUserReportHandler) List(c *gin.Context) {
	f, shortCircuited, ok := bindReportFilter(c, h.Handler, h.channelSvc, false)
	if !ok {
		return
	}
	if shortCircuited {
		httpx.Success(c, httpx.WithData(gin.H{"list": []svcStats.UserReportRow{}, "total": 0, "summary": nil}))
		return
	}
	rows, total, summary, err := h.svc.UserList(c.Request.Context(), f)
	if err != nil {
		httpx.Fail(c, httpx.WithMessage("query failed: "+err.Error()))
		return
	}
	httpx.Success(c, httpx.WithData(gin.H{"list": rows, "total": total, "summary": summary}))
}

// Export CSV 导出（不分页，含总计行）
func (h *StatsUserReportHandler) Export(c *gin.Context) {
	f, shortCircuited, ok := bindReportFilter(c, h.Handler, h.channelSvc, true)
	if !ok {
		return
	}
	var rows []svcStats.UserReportRow
	var summary *svcStats.UserReportRow
	if !shortCircuited {
		var err error
		rows, _, summary, err = h.svc.UserList(c.Request.Context(), f)
		if err != nil {
			httpx.Fail(c, httpx.WithMessage("export failed: "+err.Error()))
			return
		}
	}
	titles := []string{"日期", "用户ID", "用户信息", "国家", "用户类型", "上级ID", "渠道充值金额", "数字币充值", "信用卡充值", "饰品充值",
		"后台充值金额", "福利金额", "免费箱子金额", "roll房奖励", "后台奖励发放", "充值奖励金额", "充值方式奖励金额",
		"库存", "余额", "提货", "用户盈亏", "注册时间", "最后登录时间"}
	data := make([][]string, 0, len(rows)+1)
	for _, r := range rows {
		data = append(data, userReportCSVRow(r.Date, r.UserID, r.Nickname, r.Country, userReportTypeLabel(r.UserType, r.IsAgent), r.ParentID,
			r.RechargeAmount, r.RechargeCoin, r.RechargeCard, r.RechargeSkin, r.RechargeAdmin,
			r.WelfareTotal, r.WelfareFreeBox, r.WelfareRoll, r.WelfareGrant, r.BonusPromo, r.BonusMethod,
			r.InventoryEnd, r.BalanceEnd, r.PickupAmount, r.ProfitLoss, r.JoinTime, r.LoginTime))
	}
	if summary != nil {
		data = append(data, userReportCSVRow("", 0, "总计", "", "", 0,
			summary.RechargeAmount, summary.RechargeCoin, summary.RechargeCard, summary.RechargeSkin, summary.RechargeAdmin,
			summary.WelfareTotal, summary.WelfareFreeBox, summary.WelfareRoll, summary.WelfareGrant, summary.BonusPromo, summary.BonusMethod,
			summary.InventoryEnd, summary.BalanceEnd, summary.PickupAmount, summary.ProfitLoss, "", ""))
	}
	writeReportCSV(c, "user_report", titles, data)
}

func userReportCSVRow(date string, userID int64, nickname, country, typeLabel string, parentID int64,
	recharge, coin, card, skin, admin, welfare, freeBox, roll, grant, bonusPromo, bonusMethod float64,
	inventory, balance *float64, pickup float64, profitLoss *float64, joinTime, loginTime string) []string {
	idText := ""
	if userID > 0 {
		idText = csvNum(userID)
	}
	parentText := ""
	if parentID > 0 {
		parentText = csvNum(parentID)
	}
	return []string{date, idText, nickname, country, typeLabel, parentText,
		csvNum(recharge), csvNum(coin), csvNum(card), csvNum(skin), csvNum(admin),
		csvNum(welfare), csvNum(freeBox), csvNum(roll), csvNum(grant), csvNum(bonusPromo), csvNum(bonusMethod),
		csvOpt(inventory), csvOpt(balance), csvNum(pickup), csvOpt(profitLoss), joinTime, loginTime}
}

// userReportTypeLabel 用户类型展示：主播 / 用户代理（is_agent）/ 用户
func userReportTypeLabel(userType, isAgent int) string {
	switch {
	case userType == biz.UserTypeAnchor:
		return "主播"
	case isAgent == 1:
		return "用户代理"
	default:
		return "用户"
	}
}

// RegisterRoutes 注册路由（列表 + 导出，不提供增删改）
func (h *StatsUserReportHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterListRoute(h, group)
	group.POST("/export", middleware.AdminAuth(), middleware.AdminPermission(), h.Export)
}
