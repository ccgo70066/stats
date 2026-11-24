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

// AgentService 代理中心服务：资料、收益 / 积分变动记录、名下用户充值记录
// 全部查询以代理 ID 恒定限定，身份取自认证中间件注入的会话，不接受前端指定
type AgentService struct {
	agentRepo    *repoPromotion.PromotionAgentRepository
	balanceRepo  *repoPromotion.PromotionAgentBalancelogRepository
	scoreRepo    *repoPromotion.PromotionAgentScoreLogRepository
	rechargeRepo *repoUser.RechargeRepository
	configRepo   *repoCommon.ConfigRepository
	// 统计仓储无状态（统一基于全局 / extra db），在构造内自行装配，避免构造参数膨胀
	userRepo     *repoUser.UserRepository
	withdrawRepo *repoPromotion.PromotionAgentWithdrawRepository
}

// NewAgentService 创建代理中心服务实例
func NewAgentService(
	agentRepo *repoPromotion.PromotionAgentRepository,
	balanceRepo *repoPromotion.PromotionAgentBalancelogRepository,
	scoreRepo *repoPromotion.PromotionAgentScoreLogRepository,
	rechargeRepo *repoUser.RechargeRepository,
	configRepo *repoCommon.ConfigRepository,
) *AgentService {
	return &AgentService{
		agentRepo:    agentRepo,
		balanceRepo:  balanceRepo,
		scoreRepo:    scoreRepo,
		rechargeRepo: rechargeRepo,
		configRepo:   configRepo,
		userRepo:     repoUser.NewUserRepository(),
		withdrawRepo: repoPromotion.NewPromotionAgentWithdrawRepository(),
	}
}

// Profile 代理资料：重新按主键取最新行（避免会话快照滞后），并补全公司 / 业务部门 / 所属业务员名称与推广链接
func (s *AgentService) Profile(ctx context.Context, agentID uint) (*dto.AgentProfile, error) {
	agent, err := s.agentRepo.Get(ctx, repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(agentID), 10),
		Preloads: []repository.Preload{
			{Association: "PromotionCompany"},
			{Association: "PromotionPromoter"},
			{Association: "PromotionChannel"},
		},
	})
	if err != nil {
		return nil, err
	}

	profile := &dto.AgentProfile{
		ID:            agent.ID,
		Code:          strings.TrimSpace(agent.Code),
		Level:         util.FromPtr(agent.Level),
		Balance:       agent.Balance,
		Score:         util.FromPtr(agent.Score),
		TotalAmount:   agent.TotalAmount,
		TotalRecharge: util.FromPtr(agent.TotalRecharge),
		TotalCount:    util.FromPtr(agent.TotalCount),
		Status:        agent.Status,
	}
	if agent.CreatedAt != nil {
		profile.CreatedAt = agent.CreatedAt.Format("2006-01-02 15:04:05")
	}
	if agent.PromotionCompany != nil {
		profile.CompanyName = agent.PromotionCompany.Name
	}
	if agent.PromotionPromoter != nil {
		profile.PromoterName = agent.PromotionPromoter.Name
	}
	if agent.PromotionChannel != nil {
		profile.ChannelName = agent.PromotionChannel.Name
	}

	// 推广链接：与后台列表口径一致，按 prefix_url 配置 + 编码拼接，配置缺失时为空
	if prefix, err := s.linkPrefix(ctx); err == nil && prefix != "" && profile.Code != "" {
		profile.LinkURL = prefix + profile.Code
	}
	return profile, nil
}

// SwitchLang 将代理选择的界面语言写入 promotion_agent.lang
func (s *AgentService) SwitchLang(ctx context.Context, agentID uint, lang string) error {
	return s.agentRepo.Update(ctx, map[string]any{"lang": lang}, repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(agentID), 10),
	})
}

// BalanceLogs 本代理收益变动记录，按 ID 倒序分页
func (s *AgentService) BalanceLogs(ctx context.Context, agentID uint, page, limit int) ([]model.PromotionAgentBalancelog, int64, error) {
	page, limit = normalizePage(page, limit)
	scopes := []func(*gorm.Statement){whereScope("agent_id = ?", agentID)}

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

// ScoreLogs 本代理积分变动记录，按 ID 倒序分页
func (s *AgentService) ScoreLogs(ctx context.Context, agentID uint, page, limit int) ([]model.PromotionAgentScoreLog, int64, error) {
	page, limit = normalizePage(page, limit)
	scopes := []func(*gorm.Statement){whereScope("agent_id = ?", agentID)}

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

// Recharges 本代理名下普通用户与主播的充值记录（仅支付成功），口径与后台充值列表一致
// 数据在外部业务库，按业务用户表绑定的代理记录 ID 限定下单用户归属
func (s *AgentService) Recharges(ctx context.Context, agentID uint, page, limit int) ([]dto.UserRechargeRow, int64, error) {
	page, limit = normalizePage(page, limit)
	if agentID == 0 {
		return []dto.UserRechargeRow{}, 0, nil
	}

	rows, total, err := s.rechargeRepo.ListRows(ctx, repoUser.RechargeQuery{
		Statuses:  []int{rechargeVisibleStatus},
		Types:     []int{biz.UserTypeUser, biz.UserTypeAnchor},
		AgentIDs:  []int64{int64(agentID)},
		SortField: "created_at",
		SortDesc:  true,
		Page:      page,
		Limit:     limit,
	})
	if err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// linkPrefix 读取推广链接前缀（推广分组的 prefix_url 配置），未配置时返回空串
func (s *AgentService) linkPrefix(ctx context.Context) (string, error) {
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
