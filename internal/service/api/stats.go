package api

import (
	"context"
	"strconv"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// pendingWithdrawStatuses 在途提现单据状态：待审核 / 到账异常 / 处理中（驳回与已到账不属于在途）
var pendingWithdrawStatuses = []int8{model.WithdrawStatusPending, model.WithdrawStatusFailed, model.WithdrawStatusProcessing}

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

	return &dto.AgentStats{
		TodayNewUsers:     todayNewUsers,
		YesterdayNewUsers: yesterdayNewUsers,
		TotalUsers:        totalUsers,
		TotalIncome:       agent.TotalAmount,
		TotalWithdraw:     totalWithdraw,
		PendingWithdraw:   pendingWithdraw,
	}, nil
}
