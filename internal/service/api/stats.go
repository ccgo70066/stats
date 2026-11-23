package api

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"
)

// pendingWithdrawStatuses 在途提现单据状态：待审核 / 到账异常 / 处理中（驳回与已到账不属于在途）
var pendingWithdrawStatuses = []int8{model.WithdrawStatusPending, model.WithdrawStatusFailed, model.WithdrawStatusProcessing}

// configKeyAmountRate 分成比例在配置表中的变量名
const configKeyAmountRate = "amount_rate"

// Stats 代理统计：今日 / 昨日新增与名下总用户数取自业务库用户表（按 join_time 判定），
// 总收益取代理行维护值，总提现 / 在途提现按提现单申请金额汇总
func (s *AgentService) Stats(ctx context.Context, agentID uint) (*dto.AgentStats, error) {
	now := time.Now()
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	yesterdayStart := todayStart.AddDate(0, 0, -1)

	todayNewUsers, err := s.userRepo.CountByAgent(ctx, int64(agentID), &todayStart, nil)
	if err != nil {
		return nil, err
	}
	yesterdayNewUsers, err := s.userRepo.CountByAgent(ctx, int64(agentID), &yesterdayStart, &todayStart)
	if err != nil {
		return nil, err
	}
	totalUsers, err := s.userRepo.CountByAgent(ctx, int64(agentID), nil, nil)
	if err != nil {
		return nil, err
	}

	agent, err := s.agentRepo.Get(ctx, repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(agentID), 10),
	})
	if err != nil {
		return nil, err
	}

	totalWithdraw, err := s.withdrawRepo.SumAmountByStatuses(ctx, agentID, []int8{model.WithdrawStatusPaid})
	if err != nil {
		return nil, err
	}
	pendingWithdraw, err := s.withdrawRepo.SumAmountByStatuses(ctx, agentID, pendingWithdrawStatuses)
	if err != nil {
		return nil, err
	}

	amountRate, err := s.amountRate(ctx)
	if err != nil {
		return nil, err
	}

	return &dto.AgentStats{
		TodayNewUsers:     todayNewUsers,
		YesterdayNewUsers: yesterdayNewUsers,
		TotalUsers:        totalUsers,
		TotalIncome:       agent.TotalAmount,
		TotalWithdraw:     totalWithdraw,
		PendingWithdraw:   pendingWithdraw,
		Balance:           agent.Balance,
		Level:             util.FromPtr(agent.Level),
		AmountRate:        amountRate,
	}, nil
}

// amountRate 读取配置表中 amount_rate 的值，未配置或无法解析为数值时按零值处理
func (s *AgentService) amountRate(ctx context.Context) (float64, error) {
	values, err := s.configRepo.GetConfigs(ctx, []string{configKeyAmountRate})
	if err != nil {
		return 0, err
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(values[configKeyAmountRate]), 64)
	if v < 0 {
		return 0, nil
	}
	return v, nil
}
