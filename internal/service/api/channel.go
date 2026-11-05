package api

import (
	"context"
	"strconv"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoScore "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion/score"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
)

// 与后台对账口径保持一致的常量
const (
	rechargeVisibleStatus = 1 // 充值记录仅呈现支付成功订单
	promotionConfigGroup  = "promotion"
	configKeyPrefixURL    = "prefix_url"
)

// ChannelService 渠道中心服务：资料、收益 / 积分变动记录、名下用户充值记录
// 全部查询以渠道 ID / 渠道编码恒定限定，身份取自认证中间件注入的会话，不接受前端指定
type ChannelService struct {
	channelRepo  *repoPromotion.PromotionChannelRepository
	balanceRepo  *repoPromotion.PromotionBalancelogRepository
	scoreRepo    *repoScore.PromotionScoreLogRepository
	rechargeRepo *repoUser.RechargeRepository
	configRepo   *repoCommon.ConfigRepository
}

// NewChannelService 创建渠道中心服务实例
func NewChannelService(
	channelRepo *repoPromotion.PromotionChannelRepository,
	balanceRepo *repoPromotion.PromotionBalancelogRepository,
	scoreRepo *repoScore.PromotionScoreLogRepository,
	rechargeRepo *repoUser.RechargeRepository,
	configRepo *repoCommon.ConfigRepository,
) *ChannelService {
	return &ChannelService{
		channelRepo:  channelRepo,
		balanceRepo:  balanceRepo,
		scoreRepo:    scoreRepo,
		rechargeRepo: rechargeRepo,
		configRepo:   configRepo,
	}
}

// Profile 渠道资料：重新按主键取最新行（避免会话快照滞后），并补全公司 / 业务员名称与推广链接
func (s *ChannelService) Profile(ctx context.Context, channelID uint) (*dto.ChannelProfile, error) {
	channel, err := s.channelRepo.Get(ctx, repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(channelID), 10),
		Preloads: []repository.Preload{
			{Association: "PromotionCompany"},
			{Association: "PromotionPromoter"},
		},
	})
	if err != nil {
		return nil, err
	}

	profile := &dto.ChannelProfile{
		ID:            channel.ID,
		Name:          channel.Name,
		Code:          strings.TrimSpace(util.FromPtr(channel.Code)),
		Username:      channel.Username,
		Level:         util.FromPtr(channel.Level),
		Balance:       channel.Balance,
		Score:         util.FromPtr(channel.Score),
		TotalAmount:   channel.TotalAmount,
		TotalRecharge: util.FromPtr(channel.TotalRecharge),
		TotalCount:    util.FromPtr(channel.TotalCount),
		Status:        channel.Status,
	}
	if channel.CreatedAt != nil {
		profile.CreatedAt = channel.CreatedAt.Format("2006-01-02 15:04:05")
	}
	if channel.PromotionCompany != nil {
		profile.CompanyName = channel.PromotionCompany.Name
	}
	if channel.PromotionPromoter != nil {
		profile.PromoterName = channel.PromotionPromoter.Name
	}

	// 推广链接：与后台列表口径一致，按 prefix_url 配置 + 渠道编码拼接，配置缺失时为空
	if prefix, err := s.linkPrefix(ctx); err == nil && prefix != "" && profile.Code != "" {
		profile.LinkURL = prefix + profile.Code
	}
	return profile, nil
}

// BalanceLogs 本渠道收益变动记录，按 ID 倒序分页
func (s *ChannelService) BalanceLogs(ctx context.Context, channelID uint, page, limit int) ([]model.PromotionBalancelog, int64, error) {
	page, limit = normalizePage(page, limit)
	scopes := []func(*gorm.Statement){whereScope("channel_id = ?", channelID)}

	total, err := s.balanceRepo.Count(ctx, repository.Options{Scopes: scopes})
	if err != nil {
		return nil, 0, err
	}

	// 主键倒序 + 分页仅作用于列表查询，计数无需排序
	list, err := s.balanceRepo.List(ctx, repository.Options{
		Scopes: append(scopes, orderIDDescScope(), service.BuildPaginateScope(page, limit)),
	})
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// ScoreLogs 本渠道积分变动记录，按 ID 倒序分页
func (s *ChannelService) ScoreLogs(ctx context.Context, channelID uint, page, limit int) ([]model.PromotionScoreLog, int64, error) {
	page, limit = normalizePage(page, limit)
	scopes := []func(*gorm.Statement){whereScope("channel_id = ?", channelID)}

	total, err := s.scoreRepo.Count(ctx, repository.Options{Scopes: scopes})
	if err != nil {
		return nil, 0, err
	}

	list, err := s.scoreRepo.List(ctx, repository.Options{
		Scopes: append(scopes, orderIDDescScope(), service.BuildPaginateScope(page, limit)),
	})
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// Recharges 本渠道名下普通用户与主播的充值记录（仅支付成功），口径与后台充值列表一致
// 数据在外部业务库，按本渠道编码限定下单用户归属
func (s *ChannelService) Recharges(ctx context.Context, code string, page, limit int) ([]dto.UserRechargeRow, int64, error) {
	page, limit = normalizePage(page, limit)
	if strings.TrimSpace(code) == "" {
		return []dto.UserRechargeRow{}, 0, nil
	}

	rows, total, err := s.rechargeRepo.ListRows(ctx, repoUser.RechargeQuery{
		Statuses:     []int{rechargeVisibleStatus},
		Types:        []int{biz.UserTypeUser, biz.UserTypeAnchor},
		ChannelCodes: []string{code},
		SortField:    "created_at",
		SortDesc:     true,
		Page:         page,
		Limit:        limit,
	})
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// linkPrefix 读取渠道推广链接前缀（推广分组的 prefix_url 配置），未配置时返回空串
func (s *ChannelService) linkPrefix(ctx context.Context) (string, error) {
	cfg, err := s.configRepo.GetConfigsByGroup(ctx, promotionConfigGroup)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(cfg[configKeyPrefixURL]), nil
}

// orderIDDescScope 主键倒序 Scope，保证分页结果稳定
func orderIDDescScope() func(*gorm.Statement) {
	return func(stmt *gorm.Statement) { stmt.Order("id DESC") }
}
