package stats

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
)

// OnlineOperation 在线人数采样：统计各渠道当前在线用户数，写入当日运营统计行的活跃人数
// 渠道位于主库，在线标记位于外部业务库，跨库无法直接 JOIN，
// 故业务库先按渠道编码聚合，再在内存中与渠道记录对齐
type OnlineOperation struct {
	repo     *repoStats.StatsOperationRepository
	userRepo *repoUser.UserRepository
}

// NewOnlineOperation 创建在线人数采样实例
// 业务库仓储按 database.extra 中的实例装配，由调用方注入以保持分层依赖方向
func NewOnlineOperation(repo *repoStats.StatsOperationRepository, userRepo *repoUser.UserRepository) *OnlineOperation {
	return &OnlineOperation{repo: repo, userRepo: userRepo}
}

// Run 以当前时间为基准执行一次采样，供定时任务直接挂载
func (o *OnlineOperation) Run(ctx context.Context) error {
	return o.Sample(ctx, time.Now())
}

// Sample 采样 now 所在统计日各渠道的在线人数并覆盖写入运营统计
// 只覆盖 active 一列，运营统计行的其余指标仍由运营侧维护；未挂渠道的散客不计入任何渠道
func (o *OnlineOperation) Sample(ctx context.Context, now time.Time) error {
	channels, err := gorm.G[model.PromotionChannel](database.DB().WithContext(ctx)).Find(ctx)
	if err != nil {
		return fmt.Errorf("查询推广渠道: %w", err)
	}
	if len(channels) == 0 {
		return nil
	}

	online, err := o.userRepo.CountOnlineUsersByChannel(ctx)
	if err != nil {
		return fmt.Errorf("统计渠道在线人数: %w", err)
	}

	// 以渠道为主线，业务库无在线记录的渠道写 0，避免残留上一次采样值
	actives := make(map[int64]int, len(channels))
	for _, ch := range channels {
		code := strings.TrimSpace(util.FromPtr(ch.Code))
		actives[int64(ch.ID)] = int(online[code])
	}

	return o.repo.UpsertDailyActive(ctx, dayStart(now), actives)
}

// dayStart 给定时间所在日期的零点
func dayStart(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}
