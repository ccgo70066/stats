package promotion

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	svcStats "github.com/ai-go-hub/ai-go-admin/internal/service/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// RechargeSettle 业务员充值结算：按「业务员编码 + 日期」把新增充值金额累加到运营统计与推广统计，
// 并为业务员累计充值流水与经验、按等级赠送比例结算收益到余额与总收益，
// 同时留下收益变动与积分变动两条日志；消息带 agent_id 时在同一事务内同构结算代理侧
//
// 口径（与运营侧约定一致）：
//   - 经验（score）即累计充值流水，与 total_recharge 同步累加本次金额；
//   - 收益 = 本次充值金额 × 充值前等级的赠送比例 ÷ 100，比例取 promotion_level.give_rate（百分数）；
//     本笔收益不随本次充值导致的升级而上浮；
//   - 等级按累加后的经验对照等级门槛重算，口径与 SetScore 一致（取启用等级中门槛不超过经验的最大等级，无匹配归 0）；
//   - 代理侧与业务员侧同构：total_recharge 与 score 均按本次充值金额 1:1 累加，收益累加到 balance 与 total_amount，
//     等级按累加后的经验（score）对照 promotion_level.score 门槛重算，积分日志记 score 前后变化；
//   - 推广统计与代理统计各自累加当日行的 today_recharge，使推送当天即可在两页看到数据，
//     推广统计的其余统计列仍由每日定时任务按业务库全量口径重建；
//   - 全部写库动作在同一事务内完成，任一环节失败整体回滚，重试时不会留下半笔账
type RechargeSettle struct {
	statsRepo          *repoStats.StatsOperationRepository
	statsPromotionRepo *repoStats.StatsPromotionRepository
	channelRepo        *repoPromotion.PromotionChannelRepository
	statsAgentRepo     *repoStats.StatsAgentRepository
}

// NewRechargeSettle 创建业务员充值结算实例
// 仓储由调用方注入以保持分层依赖方向
func NewRechargeSettle(statsRepo *repoStats.StatsOperationRepository, statsPromotionRepo *repoStats.StatsPromotionRepository, channelRepo *repoPromotion.PromotionChannelRepository, statsAgentRepo *repoStats.StatsAgentRepository) *RechargeSettle {
	return &RechargeSettle{statsRepo: statsRepo, statsPromotionRepo: statsPromotionRepo, channelRepo: channelRepo, statsAgentRepo: statsAgentRepo}
}

// Settle 结算一条充值消息，业务员编码未匹配到业务员、带 agent_id 但主键与绑定用户 ID 均未匹配到代理、日期非法均返回错误，交由队列驱动重试
func (s *RechargeSettle) Settle(ctx context.Context, msg dto.RechargeSettleMessage) error {
	code := strings.TrimSpace(msg.ChannelCode)
	if code == "" {
		return errors.New("promoter code is empty")
	}
	day, err := svcStats.ParseStatDate(msg.Date)
	if err != nil {
		return err
	}

	return s.channelRepo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 行锁读取业务员：日志要记「变更前/变更后」，锁行避免并发结算与累计值错位
		var channel model.PromotionChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&channel, "code = ?", code).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("promoter code %q matched no promoter", code)
			}
			return fmt.Errorf("lock promoter %q: %w", code, err)
		}

		scoreBefore := util.FromPtr(channel.Score)
		rate, err := settleRate(ctx, tx, int64(util.FromPtr(channel.Level)), scoreBefore)
		if err != nil {
			return err
		}
		income := roundMoney(msg.Amount * rate / 100)

		scoreAfter := scoreBefore + msg.Amount
		balanceBefore, balanceAfter := channel.Balance, channel.Balance+income

		// 等级按累加后的经验重算，本笔收益仍按充值前等级比例（rate 已取）
		newLevel, err := reachLevel(ctx, tx, scoreAfter)
		if err != nil {
			return err
		}

		// 金额列一律走累加表达式，与行锁读到的前后值同源；等级为覆盖赋值
		asgs := []clause.Assigner{
			clause.Assignment{Column: clause.Column{Name: "total_recharge"}, Value: gorm.Expr("COALESCE(total_recharge, 0) + ?", msg.Amount)},
			clause.Assignment{Column: clause.Column{Name: "score"}, Value: gorm.Expr("COALESCE(score, 0) + ?", msg.Amount)},
			clause.Assignment{Column: clause.Column{Name: "balance"}, Value: gorm.Expr("COALESCE(balance, 0) + ?", income)},
			clause.Assignment{Column: clause.Column{Name: "total_amount"}, Value: gorm.Expr("COALESCE(total_amount, 0) + ?", income)},
			clause.Assignment{Column: clause.Column{Name: "level"}, Value: newLevel},
		}
		if _, err := gorm.G[model.PromotionChannel](tx).Where("id = ?", channel.ID).Set(asgs...).Update(ctx); err != nil {
			return fmt.Errorf("settle recharge income for promoter %d: %w", channel.ID, err)
		}

		// 运营统计的当日充值金额，与本结算同事务保证两张表不错账
		acc := repoStats.OperationAccumulate{Amount: msg.Amount}
		if err := s.statsRepo.AccumulateDailyTx(ctx, tx, day, int64(channel.ID), acc); err != nil {
			return err
		}

		// 推广统计的当日团队充值同样实时累加，避免推送当天推广统计无数据
		if err := s.statsPromotionRepo.AccumulateRechargeTx(ctx, tx, day, int64(channel.ID), msg.Amount); err != nil {
			return err
		}

		if err := createSettleLogs(ctx, tx, int64(channel.ID), msg.Amount, income,
			scoreBefore, scoreAfter, balanceBefore, balanceAfter); err != nil {
			return err
		}

		// 消息带 agent_id 时在同事务内结算代理侧（主键或绑定用户 ID 均可），任一环节失败与业务员侧一并回滚
		if msg.AgentID != nil && *msg.AgentID > 0 {
			if err := s.settleAgent(ctx, tx, *msg.AgentID, day, msg.Amount); err != nil {
				return err
			}
		}
		return nil
	})
}

// createSettleLogs 写入本次结算的两条变动日志：
// 积分变动记充值金额（经验即充值流水），收益变动记本次结算的收益并以业务员余额作为变更前/变更后；
// total_amount 为累计收益不单独记日志，与 balance 同增同一收益额
func createSettleLogs(ctx context.Context, tx *gorm.DB, channelID int64, amount, income,
	scoreBefore, scoreAfter, balanceBefore, balanceAfter float64) error {
	memo := fmt.Sprintf("业务员充值%.2f", amount)

	scoreLog := model.PromotionScoreLog{
		ChannelID: channelID,
		Score:     amount,
		Before:    scoreBefore,
		After:     scoreAfter,
		Memo:      &memo,
	}
	if err := gorm.G[model.PromotionScoreLog](tx).Create(ctx, &scoreLog); err != nil {
		return fmt.Errorf("write score change log: %w", err)
	}

	balanceLog := model.PromotionBalancelog{
		ChannelID: channelID,
		Amount:    income,
		Before:    balanceBefore,
		After:     balanceAfter,
		Memo:      &memo,
	}
	if err := gorm.G[model.PromotionBalancelog](tx).Create(ctx, &balanceLog); err != nil {
		return fmt.Errorf("write income change log: %w", err)
	}
	return nil
}

// giveRateOfLevel 取指定等级的赠送比例（百分数）与等级是否命中配置，第二个返回值区分「比例为 0」与「等级未配置或已禁用」
func giveRateOfLevel(ctx context.Context, tx *gorm.DB, level int64) (float64, bool, error) {
	got, err := gorm.G[model.PromotionLevel](tx).
		Where("level = ? AND status = ?", level, true).First(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("query gift ratio of level %d: %w", level, err)
	}
	return got.GiveRate, true, nil
}

// settleRate 取本笔充值的赠送比例：档案等级能命中启用配置即按其比例；
// 命中不到（含新建档案时尚未落级的 0 级、该等级被停用）回落按充值前经验已达的启用等级取档，避免首笔按 0% 结算
func settleRate(ctx context.Context, tx *gorm.DB, level int64, score float64) (float64, error) {
	rate, found, err := giveRateOfLevel(ctx, tx, level)
	if err != nil || found {
		return rate, err
	}
	reached, err := reachLevel(ctx, tx, score)
	if err != nil {
		return 0, err
	}
	if reached == level {
		return 0, nil
	}
	rate, _, err = giveRateOfLevel(ctx, tx, reached)
	return rate, err
}

// reachLevel 按变更后经验取已达到的最高启用等级（门槛不超过经验），无任何门槛满足时归 0
func reachLevel(ctx context.Context, tx *gorm.DB, score float64) (int64, error) {
	reached, err := gorm.G[model.PromotionLevel](tx).
		Where("status = ? AND score <= ?", true, score).
		Order("score DESC, level DESC").First(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("recalculate level: %w", err)
	}
	return reached.Level, nil
}

// settleAgent 代理侧充值结算：消息中的 agent_id 兼容两种口径，优先按主键 id、未命中再按绑定用户 ID（user_id）定位推广代理，
// 充值流水累加到 total_recharge 并按 1:1 同步累加积分 score，等级按累加后的 score 对照门槛重算 level，
// 按充值前等级的赠送比例把收益分别累加到 balance 与 total_amount，写入代理积分（记 score 前后）与收益（记余额前后）变动日志各一条，
// 并把充值金额累加到 stats_agent 当日行（无行则新建）；日志与统计的 agent_id 均取代理主键，全部复用调用方事务
func (s *RechargeSettle) settleAgent(ctx context.Context, tx *gorm.DB, agentID int64, day time.Time, amount float64) error {
	// 行锁读取代理：日志要记「变更前/变更后」，锁行避免并发结算与累计值错位；
	// 主键未命中再按绑定用户 ID 查一轮，兼容生产者两种投递口径（主键为小自增数、user_id 为大位数，实际不会互撞）
	var agent model.PromotionAgent
	find := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&agent, "id = ?", agentID).Error
	if errors.Is(find, gorm.ErrRecordNotFound) {
		find = tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&agent, "user_id = ?", agentID).Error
	}
	if errors.Is(find, gorm.ErrRecordNotFound) {
		return fmt.Errorf("agent ID %d matched no promotion agent by primary key or bound user ID", agentID)
	}
	if find != nil {
		return fmt.Errorf("lock agent %d: %w", agentID, find)
	}
	agentID = int64(agent.ID)

	scoreBefore := util.FromPtr(agent.Score)
	rate, err := settleRate(ctx, tx, int64(util.FromPtr(agent.Level)), scoreBefore)
	if err != nil {
		return err
	}
	income := roundMoney(amount * rate / 100)

	// 充值流水累加到 total_recharge 并按 1:1 同步累加积分 score，本笔收益分别累加到 balance 与 total_amount（与业务员口径一致）
	scoreAfter := scoreBefore + amount
	balanceBefore, balanceAfter := agent.Balance, agent.Balance+income

	// 等级按累加后的经验（score）对照 promotion_level.score 门槛重算，本笔收益仍按充值前等级比例（rate 已取）
	newLevel, err := reachLevel(ctx, tx, scoreAfter)
	if err != nil {
		return err
	}

	asgs := []clause.Assigner{
		clause.Assignment{Column: clause.Column{Name: "total_recharge"}, Value: gorm.Expr("COALESCE(total_recharge, 0) + ?", amount)},
		clause.Assignment{Column: clause.Column{Name: "score"}, Value: gorm.Expr("COALESCE(score, 0) + ?", amount)},
		clause.Assignment{Column: clause.Column{Name: "balance"}, Value: gorm.Expr("COALESCE(balance, 0) + ?", income)},
		clause.Assignment{Column: clause.Column{Name: "total_amount"}, Value: gorm.Expr("COALESCE(total_amount, 0) + ?", income)},
		clause.Assignment{Column: clause.Column{Name: "level"}, Value: newLevel},
	}
	if _, err := gorm.G[model.PromotionAgent](tx).Where("id = ?", agentID).Set(asgs...).Update(ctx); err != nil {
		return fmt.Errorf("settle recharge income for agent %d: %w", agentID, err)
	}

	memo := fmt.Sprintf("代理充值%.2f", amount)

	scoreLog := model.PromotionAgentScoreLog{
		AgentID: agentID,
		Score:   amount,
		Before:  scoreBefore,
		After:   scoreAfter,
		Memo:    &memo,
	}
	if err := gorm.G[model.PromotionAgentScoreLog](tx).Create(ctx, &scoreLog); err != nil {
		return fmt.Errorf("write agent score change log: %w", err)
	}

	balanceLog := model.PromotionAgentBalancelog{
		AgentID: agentID,
		Amount:  income,
		Before:  balanceBefore,
		After:   balanceAfter,
		Memo:    &memo,
	}
	if err := gorm.G[model.PromotionAgentBalancelog](tx).Create(ctx, &balanceLog); err != nil {
		return fmt.Errorf("write agent income change log: %w", err)
	}

	return s.statsAgentRepo.AccumulateRechargeTx(ctx, tx, day, agentID, amount)
}

// roundMoney 金额按两位小数四舍五入，与收益 / 余额列的 decimal(10,2) 精度对齐
func roundMoney(v float64) float64 {
	return math.Round(v*100) / 100
}
