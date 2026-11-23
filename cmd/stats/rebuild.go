package stats

import (
	"context"
	"fmt"
	"time"

	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/spf13/cobra"
)

// maxRebuildDays 单次重构的最大天数
// 重构一次取回整段区间的按日聚合后在内存切窗，不像补算那样逐日查库，故放宽到十年以覆盖历史口径修正
const maxRebuildDays = 3660

// rebuildCmd 构造统计全量重构子命令
func rebuildCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rebuild",
		Short: "重构全部统计数据与代理累计",
		Long: "以业务库源数据为准重建推广统计、代理统计、运营统计，按成功订单逐笔重放代理累计（累计充值 / 累计人数 / 总分成 / 分成余额），并重算业务员累计（累计充值 / 累计人数）\n" +
			"用法：--from 与 --to 指定重构的统计日闭区间，均可省略\n" +
			"--from 缺省取业务库可重构的最早数据日，--to 缺省为昨日统计日\n" +
			"注意：代理与业务员累计按当前绑定关系重放，改绑用户会重新归属；分成余额等于总分成，不扣减已发生的提现；" +
			"人工调整过的经验与收益会被重算结果覆盖；业务员仅重建累计充值与累计人数，分成相关列不变",
		RunE: func(cmd *cobra.Command, args []string) error {
			from, _ := cmd.Flags().GetString("from")
			to, _ := cmd.Flags().GetString("to")

			rebuild := svcStats.NewRebuild(
				repoStats.NewStatsPromotionRepository(),
				repoStats.NewStatsAgentRepository(),
				repoStats.NewStatsOperationRepository(),
				repoUser.NewUserRepository(),
				repoUser.NewRechargeRepository(),
			)

			ctx := cmd.Context()
			start, end, err := resolveRebuildRange(ctx, rebuild, from, to)
			if err != nil {
				return err
			}

			result, err := rebuild.Run(ctx, start, end)
			if err != nil {
				return err
			}
			printRebuildResult(result)
			return nil
		},
	}
	cmd.Flags().String("from", "", "起始统计日（含），格式 2006-01-02，缺省取业务库最早数据日")
	cmd.Flags().String("to", "", "结束统计日（含），格式 2006-01-02，缺省为昨日")
	return cmd
}

// resolveRebuildRange 解析重构区间，缺省端按「最早数据日 ~ 昨日」补齐，并校验跨度上限
func resolveRebuildRange(ctx context.Context, rebuild *svcStats.Rebuild, from, to string) (start, end time.Time, err error) {
	if from == "" {
		if start, err = rebuild.EarliestDataDate(ctx); err != nil {
			return start, end, fmt.Errorf("query earliest data date in business database: %w", err)
		}
		if start.IsZero() {
			return start, end, fmt.Errorf("no data to rebuild in business database")
		}
	} else if start, err = svcStats.ParseStatDate(from); err != nil {
		return start, end, err
	}

	if to == "" {
		end = yesterday()
	} else if end, err = svcStats.ParseStatDate(to); err != nil {
		return start, end, err
	}

	if start.After(end) {
		return start, end, fmt.Errorf("start date %s is after end date %s", start.Format(time.DateOnly), end.Format(time.DateOnly))
	}
	if daysBetween(start, end) > maxRebuildDays {
		return start, end, fmt.Errorf("rebuild range exceeds %d days, please narrow it", maxRebuildDays)
	}
	return start, end, nil
}

// yesterday 昨日统计日零点，作为缺省结束统计日；只统计已完整结束的天，避免把当日进行中的数据当成全天
func yesterday() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -1)
}

// daysBetween 统计闭区间 [from, to] 的天数，按整天取整以规避跨夏令时的小时数偏差
func daysBetween(from, to time.Time) int {
	return int(to.Sub(from).Round(24*time.Hour).Hours()/24) + 1
}

// printRebuildResult 输出重构摘要：区间、三类统计行数、代理与业务员重算差异、被跳过的孤儿订单
func printRebuildResult(res *svcStats.RebuildResult) {
	fmt.Printf("重构区间：%s ~ %s，共 %d 天\n", res.From.Format(time.DateOnly), res.To.Format(time.DateOnly), res.Days)
	fmt.Printf("重建统计行：推广 %d 行 / 代理 %d 行 / 运营 %d 行\n", res.PromotionRows, res.AgentRows, res.OperationRows)

	if len(res.Accounts) == 0 {
		fmt.Println("代理累计：与业务库重放结果一致，未写回")
	} else {
		fmt.Printf("代理累计：%d 个代理已写回\n", len(res.Accounts))
		for _, d := range res.Accounts {
			fmt.Printf("  - 代理 %d(%s)：累计充值 %.2f → %.2f，累计人数 %d → %d，总分成 %.2f → %.2f，分成余额 %.2f → %.2f，经验 %.2f → %.2f，等级 %d → %d\n",
				d.AgentID, d.Code,
				d.Before.TotalRecharge, d.After.TotalRecharge,
				d.Before.TotalCount, d.After.TotalCount,
				d.Before.TotalAmount, d.After.TotalAmount,
				d.Before.Balance, d.After.Balance,
				d.Before.Score, d.After.Score,
				d.Before.Level, d.After.Level,
			)
		}
	}

	if len(res.ChannelAccounts) == 0 {
		fmt.Println("业务员累计：与业务库重算结果一致，未写回")
	} else {
		fmt.Printf("业务员累计：%d 个业务员已写回\n", len(res.ChannelAccounts))
		for _, d := range res.ChannelAccounts {
			fmt.Printf("  - 业务员 %d(%s)：累计充值 %.2f → %.2f，累计人数 %d → %d\n",
				d.ChannelID, d.Code,
				d.Before.TotalRecharge, d.After.TotalRecharge,
				d.Before.TotalCount, d.After.TotalCount,
			)
		}
	}

	if res.OrphanOrders > 0 {
		fmt.Printf("跳过孤儿订单：%d 笔（归属代理主库已不存在，代理 ID：%v）\n", res.OrphanOrders, res.OrphanAgentID)
	}
}
