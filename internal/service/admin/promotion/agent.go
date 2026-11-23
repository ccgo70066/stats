package promotion

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PromotionAgentService 推广代理服务
type PromotionAgentService struct {
	service.IService[model.PromotionAgent]
	repo          *repoPromotion.PromotionAgentRepository
	balanceLogSvc service.IService[model.PromotionAgentBalancelog] // 代理收益 / 积分变动记录服务：仅用于只读查询
	scoreLogSvc   service.IService[model.PromotionAgentScoreLog]
	paymentRepo   *repoPromotion.PromotionAgentPaymentRepository // 代理收款账号仓储
	// 数据权限口径复用业务员服务：代理已按 code 回填 company_id / promoter_id，
	// 可见范围与业务员列表完全一致（超管不受限，业务部门沿 pid 树看自身与下级，公司看名下业务部门，其余零可见）
	channelSvc *PromotionChannelService
}

// NewPromotionAgentService 创建推广代理服务实例
func NewPromotionAgentService(repo *repoPromotion.PromotionAgentRepository, channelSvc *PromotionChannelService) *PromotionAgentService {
	return &PromotionAgentService{
		IService:      service.NewService(repo),
		repo:          repo,
		balanceLogSvc: service.NewService[model.PromotionAgentBalancelog](repoPromotion.NewPromotionAgentBalancelogRepository()),
		scoreLogSvc:   service.NewService[model.PromotionAgentScoreLog](repoPromotion.NewPromotionAgentScoreLogRepository()),
		paymentRepo:   repoPromotion.NewPromotionAgentPaymentRepository(),
		channelSvc:    channelSvc,
	}
}

// VisibleChannelCodes 复用业务员服务的数据权限口径，返回当前管理员可见的业务员编码集合（代理以 code 列归属），
// 供控制器以 code IN 过滤代理列表；超管返回 nil 表示不受限，未绑定推广体系返回空切片表示零可见
func (s *PromotionAgentService) VisibleChannelCodes(ctx context.Context, adminID uint) ([]string, error) {
	return s.channelSvc.VisibleChannelCodes(ctx, adminID)
}

// AssertAgentsVisible 校验目标代理是否全部在当前管理员的数据权限范围内（代理以 code 列即业务员编码归属），
// 口径复用业务员服务的可见业务员集合，与代理列表完全一致
func (s *PromotionAgentService) AssertAgentsVisible(ctx context.Context, adminID uint, pks []string) error {
	codes, err := s.channelSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return err
	}
	if codes == nil {
		return nil
	}

	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return errors.New("missing agent ID")
	}
	if len(codes) == 0 {
		return errors.New("no permission to operate this agent")
	}

	count, err := gorm.G[model.PromotionAgent](s.repo.DB()).
		Where("id IN ?", pks).Where("code IN ?", codes).Count(ctx, "id")
	if err != nil {
		return err
	}
	// 数量对不上即为目标行不存在或不在可见范围，两种情形统一按无权处理，避免借报错探测他人数据是否存在
	if count != int64(len(pks)) {
		return errors.New("agent not found or no permission")
	}
	return nil
}

// BalanceLogs 指定代理的收益变动记录
func (s *PromotionAgentService) BalanceLogs(ctx context.Context, pk string, opts service.Options, adminID uint) ([]model.PromotionAgentBalancelog, int64, error) {
	// 所属代理由路径参数限定，无需预加载代理本身，只需操作人名称
	opts.Preloads = []repository.Preload{{Association: "Admin"}}
	return agentLogs(ctx, s, pk, adminID, opts, s.balanceLogSvc)
}

// ScoreLogs 指定代理的积分变动记录
func (s *PromotionAgentService) ScoreLogs(ctx context.Context, pk string, opts service.Options, adminID uint) ([]model.PromotionAgentScoreLog, int64, error) {
	opts.Preloads = []repository.Preload{{Association: "Admin"}}
	return agentLogs(ctx, s, pk, adminID, opts, s.scoreLogSvc)
}

// 变动记录的共用查询流程（T 为以 agent_id 关联代理的日志模型）：
// 代理 ID 取自路径参数并先校验其可见性，避免前端伪造条件翻查他人代理的记录
func agentLogs[T any](ctx context.Context, s *PromotionAgentService, pk string, adminID uint, opts service.Options, svc service.IService[T]) ([]T, int64, error) {
	if strings.TrimSpace(pk) == "" {
		return nil, 0, errors.New("missing agent ID")
	}
	if err := s.AssertAgentsVisible(ctx, adminID, []string{pk}); err != nil {
		return nil, 0, err
	}

	// 代理条件恒定置于首位，前端的筛选、排序、分页条件仍走标准 wheres
	opts.Wheres = append([]service.WhereGroup{{
		Wheres: []service.Where{{Field: "agent_id", Operator: "eq", Value: pk}},
	}}, opts.Wheres...)

	list, err := svc.List(ctx, opts)
	if err != nil {
		return nil, 0, err
	}
	total, err := svc.Count(ctx, opts)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// AgentPayments 指定代理的收款账号列表（银行卡 / 钱包各最多一条），先校验代理可见再按类型返回
func (s *PromotionAgentService) AgentPayments(ctx context.Context, pk string, adminID uint) ([]model.PromotionAgentPayment, error) {
	pk = strings.TrimSpace(pk)
	if pk == "" {
		return nil, errors.New("missing agent ID")
	}
	if err := s.AssertAgentsVisible(ctx, adminID, []string{pk}); err != nil {
		return nil, err
	}
	return gorm.G[model.PromotionAgentPayment](s.repo.DB()).
		Where("agent_id = ?", pk).
		Order("type").
		Find(ctx)
}

// SaveAgentPayments 保存指定代理的收款账号：bank / wallet 任一为 nil 表示不改动该方式；
// 提交内容全部为空则删除该方式已有记录，否则按 (agent_id, type) 新增或更新（每种方式仅一条，靠唯一索引保证）。
// 两种方式在同一事务内写入，避免部分成功导致状态不一致
func (s *PromotionAgentService) SaveAgentPayments(ctx context.Context, pk string, req dto.AgentPaymentSaveRequest, adminID uint) error {
	pk = strings.TrimSpace(pk)
	if pk == "" {
		return errors.New("missing agent ID")
	}
	if err := s.AssertAgentsVisible(ctx, adminID, []string{pk}); err != nil {
		return err
	}
	agentID, err := strconv.ParseInt(pk, 10, 64)
	if err != nil {
		return errors.New("invalid agent ID format")
	}

	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if req.Bank != nil {
			payee := strings.TrimSpace(req.Bank.PayeeName)
			account := strings.TrimSpace(req.Bank.Account)
			bankName := strings.TrimSpace(req.Bank.BankName)
			if payee == "" && account == "" && bankName == "" {
				if err := deleteAgentPayment(ctx, tx, pk, model.PaymentTypeBank); err != nil {
					return err
				}
			} else {
				if payee == "" || account == "" || bankName == "" {
					return errors.New("bank transfer requires payee name, account number and bank name")
				}
				row := &model.PromotionAgentPayment{
					AgentID:   agentID,
					Type:      model.PaymentTypeBank,
					PayeeName: payee,
					Account:   account,
					BankName:  bankName,
				}
				if err := upsertAgentPayment(ctx, tx, row, []string{"payee_name", "account", "bank_name", "updated_at"}); err != nil {
					return err
				}
			}
		}

		if req.Wallet != nil {
			currency := strings.TrimSpace(req.Wallet.Currency)
			address := strings.TrimSpace(req.Wallet.Address)
			if currency == "" && address == "" {
				if err := deleteAgentPayment(ctx, tx, pk, model.PaymentTypeWallet); err != nil {
					return err
				}
			} else {
				if currency == "" || address == "" {
					return errors.New("wallet payment requires currency and address")
				}
				row := &model.PromotionAgentPayment{
					AgentID:  agentID,
					Type:     model.PaymentTypeWallet,
					Currency: currency,
					Address:  address,
				}
				if err := upsertAgentPayment(ctx, tx, row, []string{"currency", "address", "updated_at"}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// upsertAgentPayment 按 (agent_id, type) 幂等写入一条收款记录，冲突时按 updateCols 覆盖更新
// 依赖 (agent_id, type) 唯一索引，MySQL 走 ON DUPLICATE KEY UPDATE，PostgreSQL 走 ON CONFLICT DO UPDATE
func upsertAgentPayment(ctx context.Context, tx *gorm.DB, row *model.PromotionAgentPayment, updateCols []string) error {
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "agent_id"}, {Name: "type"}},
		DoUpdates: clause.AssignmentColumns(updateCols),
	}).Create(row).Error
}

// deleteAgentPayment 删除代理某一种收款方式的已有记录（清空该方式），无记录时静默成功
func deleteAgentPayment(ctx context.Context, tx *gorm.DB, agentID, typ string) error {
	_, err := gorm.G[model.PromotionAgentPayment](tx).
		Where("agent_id = ? AND type = ?", agentID, typ).
		Delete(ctx)
	return err
}

// SetScore 按所选等级设置代理经验: 以该等级的充值门槛覆盖代理积分，并按等级表门槛重算代理等级，
// 同时把本次变更写入积分变动日志表。整体在一个事务内完成，并对代理行加锁，
// 避免并发调整导致日志中的「变更前/变更后」与实际行数据错位。口径与业务员 SetScore 一致
func (s *PromotionAgentService) SetScore(ctx context.Context, pk string, levelID uint, memo string, adminID uint) error {
	memo = strings.TrimSpace(memo)
	if pk == "" {
		return errors.New("missing agent ID")
	}
	if memo == "" {
		return errors.New("please fill in the adjustment reason")
	}

	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 行锁读取待调整的代理（泛型 API 未暴露 Clauses，此处使用传统 API）
		var agent model.PromotionAgent
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&agent, "id = ?", pk).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("agent not found")
			}
			return err
		}

		// 数据权限: 代理以 code 列（即业务员编码）归属，只能调整可见业务员名下的代理，锁行后再判避免与并发改派错位
		codes, err := s.channelSvc.VisibleChannelCodes(ctx, adminID)
		if err != nil {
			return err
		}
		if codes != nil && !slices.Contains(codes, agent.Code) {
			return errors.New("agent not found or no permission")
		}

		level, err := gorm.G[model.PromotionLevel](tx).Where("id = ? AND status = ?", levelID, true).First(ctx)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("level not found or disabled")
			}
			return err
		}

		after := level.Score
		var before float64
		if agent.Score != nil {
			before = *agent.Score
		}

		// 等级重算: 取启用等级中门槛不超过变更后经验的最大等级，无任何匹配则归 0
		var newLevel int
		reached, err := gorm.G[model.PromotionLevel](tx).
			Where("status = ? AND score <= ?", true, after).
			Order("score DESC, level DESC").
			First(ctx)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			newLevel = int(reached.Level)
		}

		if err := tx.Model(new(model.PromotionAgent)).Where("id = ?", agent.ID).
			Updates(map[string]any{"score": after, "level": newLevel}).Error; err != nil {
			return err
		}

		operator := int64(adminID)
		scoreLog := model.PromotionAgentScoreLog{
			AgentID: int64(agent.ID),
			Score:   after - before,
			Before:  before,
			After:   after,
			Memo:    &memo,
			AdminID: &operator,
		}
		return gorm.G[model.PromotionAgentScoreLog](tx).Create(ctx, &scoreLog)
	})
}
