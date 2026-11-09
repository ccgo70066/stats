package user

import (
	"context"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
)

// DashboardService 控制台汇总服务
// KPI 数据全部来自外部业务库，数据权限口径与用户 / 充值记录列表完全一致
// （按可见业务员编码白名单过滤），故复用用户服务的解析能力
type DashboardService struct {
	userSvc *Service
	repo    *repoUser.UserRepository
	rcRepo  *repoUser.RechargeRepository
}

// NewDashboardService 创建控制台汇总服务实例
func NewDashboardService(userSvc *Service, repo *repoUser.UserRepository, rcRepo *repoUser.RechargeRepository) *DashboardService {
	return &DashboardService{userSvc: userSvc, repo: repo, rcRepo: rcRepo}
}

// Summary 控制台 KPI 汇总：总用户数、今日新增用户数、总充值金额、今日充值金额
// 非超管且无任何可见业务员时直接返回全 0，无需查询业务库
func (s *DashboardService) Summary(ctx context.Context, adminID uint) (*dto.DashboardSummary, error) {
	codes, unrestricted, err := s.userSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if !unrestricted && len(codes) == 0 {
		return &dto.DashboardSummary{}, nil
	}

	// 超管不下发白名单（nil=不限制），其余管理员按可见业务员过滤
	var whitelist []string
	if !unrestricted {
		whitelist = codes
	}
	today := repoUser.TodayPeriod(time.Now())

	totalUsers, err := s.repo.CountUsers(ctx, whitelist, nil)
	if err != nil {
		return nil, err
	}
	todayNewUsers, err := s.repo.CountUsers(ctx, whitelist, &today)
	if err != nil {
		return nil, err
	}
	totalRecharge, err := s.rcRepo.SumRecharge(ctx, whitelist, nil)
	if err != nil {
		return nil, err
	}
	todayRecharge, err := s.rcRepo.SumRecharge(ctx, whitelist, &today)
	if err != nil {
		return nil, err
	}

	return &dto.DashboardSummary{
		TotalUsers:    totalUsers,
		TodayNewUsers: todayNewUsers,
		TotalRecharge: totalRecharge,
		TodayRecharge: todayRecharge,
	}, nil
}
