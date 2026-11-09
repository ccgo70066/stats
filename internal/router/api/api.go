package api

import (
	handlerAPI "github.com/ai-go-hub/ai-go-admin/internal/handler/api"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoScore "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion/score"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/router/registry"
	svcPromotion "github.com/ai-go-hub/ai-go-admin/internal/service/admin/promotion"
	svcAPI "github.com/ai-go-hub/ai-go-admin/internal/service/api"

	"github.com/gin-gonic/gin"
)

func init() {
	registry.Register(func(r *gin.Engine) {
		group := r.Group("/api")

		// 认证：发码 / 登录 / 注销
		channelRepo := repoPromotion.NewPromotionChannelRepository()
		captchaRepo := repoCommon.NewCaptchaRepository()
		authHandler := handlerAPI.NewAuthHandler(svcAPI.NewAuthService(channelRepo, captchaRepo))
		authHandler.RegisterRoutes(group)

		// 业务员中心：资料 / 收益变动 / 积分变动 / 名下用户充值记录
		channelHandler := handlerAPI.NewChannelHandler(svcAPI.NewChannelService(
			channelRepo,
			repoPromotion.NewPromotionBalancelogRepository(),
			repoScore.NewPromotionScoreLogRepository(),
			repoUser.NewRechargeRepository(),
			repoCommon.NewConfigRepository(),
		))
		channelHandler.RegisterRoutes(group)

		// 业务员提现：须知 / 目标用户检索 / 申请 / 历史
		// 服务与后台提现管理同源，两端共用同一套资金口径与状态机
		handlerAPI.NewWithdrawHandler(svcPromotion.NewPromotionWithdrawService(
			repoPromotion.NewPromotionWithdrawRepository(),
			channelRepo,
		)).RegisterRoutes(group)
	})
}
