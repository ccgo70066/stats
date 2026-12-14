package stats

import (
	"fmt"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"

	"github.com/spf13/cobra"
)

// maxBackfillDays 单次补算的最大天数，防止误填超大区间把库压垮
const maxBackfillDays = 366

// NewCommand 返回统计命令组，提供按日期重跑推广统计与全量重构统计的子命令
func NewCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "stats",
		Short:         "统计补算工具",
		Long:          "统计域的手动补算工具，用于定时任务遗漏或口径修正后重跑历史天的推广 / 代理统计",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if err := config.Init(); err != nil {
				return fmt.Errorf("initialize config: %w", err)
			}
			loc, err := time.LoadLocation(config.Get().App.Timezone)
			if err != nil {
				return fmt.Errorf("load timezone: %w", err)
			}
			time.Local = loc
			if err := database.Init(); err != nil {
				return fmt.Errorf("initialize database: %w", err)
			}
			return nil
		},
	}
	root.AddCommand(promotionCmd())
	root.AddCommand(agentCmd())
	root.AddCommand(rebuildCmd())
	return root
}

// agentCmd 构造按日期重跑代理统计的子命令
func agentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "按日期重跑代理统计（补算历史天）",
		Long: "以当前代理等级与业务库数据重建指定统计日的代理统计，逐日幂等（先清理该日旧行再整批写入）\n" +
			"用法：--date 指定单个统计日，或 --from 与 --to 指定闭区间按天补算",
		RunE: func(cmd *cobra.Command, args []string) error {
			date, _ := cmd.Flags().GetString("date")
			from, _ := cmd.Flags().GetString("from")
			to, _ := cmd.Flags().GetString("to")

			days, err := resolveDays(date, from, to)
			if err != nil {
				return err
			}

			daily := svcStats.NewDailyAgent(
				repoStats.NewStatsAgentRepository(),
				repoUser.NewUserRepository(),
				repoUser.NewRechargeRepository(),
			)

			ctx := cmd.Context()
			for _, day := range days {
				if err := daily.CollectDate(ctx, day); err != nil {
					return fmt.Errorf("rerun agent stats for %s: %w", day.Format(time.DateOnly), err)
				}
				fmt.Printf("已重跑代理统计：%s\n", day.Format(time.DateOnly))
			}
			fmt.Printf("共补算 %d 天\n", len(days))
			return nil
		},
	}
	cmd.Flags().String("date", "", "统计日，格式 2006-01-02")
	cmd.Flags().String("from", "", "起始统计日（含），与 --to 搭配按天闭区间补算")
	cmd.Flags().String("to", "", "结束统计日（含），与 --from 搭配按天闭区间补算")
	return cmd
}

// promotionCmd 构造按日期重跑推广统计的子命令
func promotionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "promotion",
		Short: "按日期重跑推广统计（补算历史天）",
		Long: "以当前业务员等级与业务库数据重建指定统计日的推广统计，逐日幂等（先清理该日旧行再整批写入）\n" +
			"用法：--date 指定单个统计日，或 --from 与 --to 指定闭区间按天补算",
		RunE: func(cmd *cobra.Command, args []string) error {
			date, _ := cmd.Flags().GetString("date")
			from, _ := cmd.Flags().GetString("from")
			to, _ := cmd.Flags().GetString("to")

			days, err := resolveDays(date, from, to)
			if err != nil {
				return err
			}

			daily := svcStats.NewDailyPromotion(
				repoStats.NewStatsPromotionRepository(),
				repoUser.NewUserRepository(),
				repoUser.NewRechargeRepository(),
			)

			ctx := cmd.Context()
			for _, day := range days {
				if err := daily.CollectDate(ctx, day); err != nil {
					return fmt.Errorf("rerun promotion stats for %s: %w", day.Format(time.DateOnly), err)
				}
				fmt.Printf("已重跑推广统计：%s\n", day.Format(time.DateOnly))
			}
			fmt.Printf("共补算 %d 天\n", len(days))
			return nil
		},
	}
	cmd.Flags().String("date", "", "统计日，格式 2006-01-02")
	cmd.Flags().String("from", "", "起始统计日（含），与 --to 搭配按天闭区间补算")
	cmd.Flags().String("to", "", "结束统计日（含），与 --from 搭配按天闭区间补算")
	return cmd
}

// resolveDays 依据参数解析待补算的统计日列表
// --date 单独指定一天；否则要求 --from 与 --to 同时给出，按天展开为闭区间
func resolveDays(date, from, to string) ([]time.Time, error) {
	if date != "" {
		if from != "" || to != "" {
			return nil, fmt.Errorf("--date cannot be mixed with --from/--to")
		}
		day, err := svcStats.ParseStatDate(date)
		if err != nil {
			return nil, err
		}
		return []time.Time{day}, nil
	}

	if (from == "") != (to == "") {
		return nil, fmt.Errorf("range backfill requires both --from and --to")
	}
	if from == "" {
		return nil, fmt.Errorf("use --date to specify a stats day, or provide both --from and --to")
	}

	start, err := svcStats.ParseStatDate(from)
	if err != nil {
		return nil, err
	}
	end, err := svcStats.ParseStatDate(to)
	if err != nil {
		return nil, err
	}
	if start.After(end) {
		return nil, fmt.Errorf("start date %s is after end date %s", start.Format(time.DateOnly), end.Format(time.DateOnly))
	}

	days := make([]time.Time, 0)
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		days = append(days, d)
		if len(days) > maxBackfillDays {
			return nil, fmt.Errorf("backfill range exceeds %d days, please narrow it", maxBackfillDays)
		}
	}
	return days, nil
}
