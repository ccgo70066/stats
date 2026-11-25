package promotion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/pkg/random"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// coinLogCommentPrefixAgent 平台币到账写业务库资金明细的备注前缀（代理提现专用），内含提现单号；
// 与业务员提现前缀区分，保证两类单据即便单号相同、目标用户相同也不会互相幂等命中
// 现仅用于驳回前校验历史单是否已实际加币
const coinLogCommentPrefixAgent = "代理提现到账："

// PromotionAgentWithdrawService 代理收益提现服务：后台代操作申请 + 列表 + 状态审核
//
// 资金口径对齐业务员提现，仅平台币多送一项为代理端特有：
//   - 申请即冻结：后台代提交时同事务扣减代理余额并写一条负数收益变动日志，驳回时原额退回；
//   - 免审核仅对银行卡 / 钱包生效：申请金额不超过免审核额度即直接置为已到账，额度为 0 或未配置一律走人工审核；平台币一律进入待审核；
//   - 平台币不收手续费并按配置 amount_rate 多送，到账金额即单据的实际到账金额，余额冻结与驳回退回仍按申请金额；
//   - 到账只推进单据状态（先占位「处理中」再置为已到账，防并发双重处理），stats 端不再写业务库加币，
//     平台币加币由业务系统按单据自行处理
//
// 数据权限口径复用业务员服务：提现单按申请时的业务部门归属快照（promoter_id）判定，与代理列表一致
type PromotionAgentWithdrawService struct {
	service.IService[model.PromotionAgentWithdraw]
	repo        *repoPromotion.PromotionAgentWithdrawRepository
	agentRepo   *repoPromotion.PromotionAgentRepository
	paymentRepo *repoPromotion.PromotionAgentPaymentRepository
	configRepo  *repoCommon.ConfigRepository
	userRepo    *repoUser.UserRepository
	userLogRepo *repoUser.UserBusinessLogRepository
	channelSvc  *PromotionChannelService
}

// NewPromotionAgentWithdrawService 创建代理收益提现服务实例
func NewPromotionAgentWithdrawService(
	repo *repoPromotion.PromotionAgentWithdrawRepository,
	agentRepo *repoPromotion.PromotionAgentRepository,
) *PromotionAgentWithdrawService {
	return &PromotionAgentWithdrawService{
		IService:    service.NewService(repo),
		repo:        repo,
		agentRepo:   agentRepo,
		paymentRepo: repoPromotion.NewPromotionAgentPaymentRepository(),
		configRepo:  repoCommon.NewConfigRepository(),
		userRepo:    repoUser.NewUserRepository(),
		userLogRepo: repoUser.NewUserBusinessLogRepository(),
		channelSvc:  NewPromotionChannelService(repoPromotion.NewPromotionChannelRepository()),
	}
}

// loadRule 读取提现规则配置（与业务员共用同一组推广配置项），单项缺失或不可解析按零值处理
func (s *PromotionAgentWithdrawService) loadRule(ctx context.Context) (*withdrawRule, error) {
	values, err := s.configRepo.GetConfigs(ctx, []string{
		configKeyWithdrawMinAmount,
		configKeyWithdrawFeeRate,
		configKeyAuditFreeAmount,
		configKeyAuditFreeGsAmount,
		configKeyAmountRate,
	})
	if err != nil {
		return nil, err
	}

	pick := func(name string) float64 {
		v, _ := strconv.ParseFloat(strings.TrimSpace(values[name]), 64)
		if v < 0 {
			return 0
		}
		return v
	}
	return &withdrawRule{
		MinAmount:     pick(configKeyWithdrawMinAmount),
		FeeRate:       pick(configKeyWithdrawFeeRate),
		AuditFreeBank: pick(configKeyAuditFreeAmount),
		AuditFreeCoin: pick(configKeyAuditFreeGsAmount),
		AmountRate:    pick(configKeyAmountRate),
	}, nil
}

// Rule 后台代操作提现须知：先校验代理在当前管理员可见范围内，再装配 RuleByAgent
func (s *PromotionAgentWithdrawService) Rule(ctx context.Context, agentPK string, adminID uint) (*dto.AgentWithdrawRule, error) {
	agentPK = strings.TrimSpace(agentPK)
	if agentPK == "" {
		return nil, errors.New("missing agent ID")
	}
	if err := s.AssertAgentsVisible(ctx, adminID, []string{agentPK}); err != nil {
		return nil, err
	}

	pk, err := strconv.ParseUint(agentPK, 10, 64)
	if err != nil {
		return nil, errors.New("invalid agent ID")
	}
	return s.RuleByAgent(ctx, uint(pk))
}

// RuleByAgent 代理端提现须知：可提现余额 + 各项限额 + 已维护的收款账号 + 绑定的平台用户，
// 身份取自登录会话，不做管理员数据权限校验
func (s *PromotionAgentWithdrawService) RuleByAgent(ctx context.Context, agentID uint) (*dto.AgentWithdrawRule, error) {
	agent, err := s.agentRepo.Get(ctx, repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(agentID), 10),
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("agent not found")
		}
		return nil, err
	}

	rule, err := s.loadRule(ctx)
	if err != nil {
		return nil, err
	}

	payments, err := gorm.G[model.PromotionAgentPayment](s.paymentRepo.DB()).
		Where("agent_id = ?", agentID).
		Order("type").
		Find(ctx)
	if err != nil {
		return nil, err
	}

	return &dto.AgentWithdrawRule{
		AgentID:         agent.ID,
		AgentName:       agent.Code,
		Balance:         agent.Balance,
		MinAmount:       rule.MinAmount,
		FeeRate:         rule.FeeRate,
		AuditFreeAmount: rule.AuditFreeBank,
		AuditFreeCoin:   rule.AuditFreeCoin,
		Payments:        payments,
		CoinUserID:      agent.UserID,
	}, nil
}

// Apply 后台代代理提交提现申请：校验代理可见后执行 apply 核心逻辑
func (s *PromotionAgentWithdrawService) Apply(ctx context.Context, req dto.AgentWithdrawCreateRequest, adminID uint) error {
	agentPK := strconv.FormatUint(uint64(req.AgentID), 10)
	if err := s.AssertAgentsVisible(ctx, adminID, []string{agentPK}); err != nil {
		return err
	}

	_, err := s.apply(ctx, applyRequest{agentID: req.AgentID, typ: req.Type, amount: req.Amount, userID: req.UserID, memo: req.Memo})
	return err
}

// ApplyByAgent 代理端自助提交提现申请：身份取自登录会话，资金口径与后台代操作完全一致；
// 银行卡 / 钱包收款信息可随申请提交并落库，未提交时回退使用已维护账号
func (s *PromotionAgentWithdrawService) ApplyByAgent(ctx context.Context, agentID uint, req dto.WithdrawApplyRequest) (*dto.WithdrawApplyResponse, error) {
	return s.apply(ctx, applyRequest{
		agentID: agentID,
		typ:     req.Type,
		amount:  req.Amount,
		userID:  req.UserID,
		memo:    req.Memo,
		bank:    req.Bank,
		wallet:  req.Wallet,
	})
}

// applyRequest 提现申请内部入参：bank / wallet 收款信息指针非 nil 表示随本次申请提交，
// 按 (代理, 方式) 落库并作为本单快照；nil 表示沿用后台已维护的收款账号，后台代操作恒不传
type applyRequest struct {
	agentID uint
	typ     string
	amount  float64
	userID  int64
	memo    string
	bank    *dto.AgentPaymentBank
	wallet  *dto.AgentPaymentWallet
}

// apply 提现申请核心：校验方式与额度、生成单号、取收款信息快照，
// 在同一事务内冻结扣减代理余额并落单；银行卡 / 钱包命中免审核额度时直接置为已到账，
// 平台币一律进入待审核，由后台审核推进状态
func (s *PromotionAgentWithdrawService) apply(ctx context.Context, r applyRequest) (*dto.WithdrawApplyResponse, error) {
	agentID, userID := r.agentID, r.userID
	typ := strings.TrimSpace(r.typ)
	if !isWithdrawType(typ) {
		return nil, errors.New("unsupported withdrawal method")
	}

	amount := roundMoney(r.amount)
	if amount <= 0 {
		return nil, errors.New("withdrawal amount must be greater than 0")
	}

	rule, err := s.loadRule(ctx)
	if err != nil {
		return nil, err
	}
	if rule.MinAmount > 0 && amount < rule.MinAmount {
		return nil, fmt.Errorf("single withdrawal amount cannot be lower than %.2f", rule.MinAmount)
	}

	fee := roundMoney(amount * rule.FeeRate / 100)
	realAmount := roundMoney(amount - fee)
	// 平台币不扣手续费且按配置比例多送：到账 = 申请金额 × (1 + amount_rate)。
	// 赠送只体现在单据的实际到账金额上，余额冻结与退回仍按申请金额，多出的部分由平台承担
	if typ == model.WithdrawTypeCoin {
		fee = 0
		realAmount = roundMoney(amount * (1 + rule.AmountRate))
	}
	if realAmount <= 0 {
		return nil, errors.New("net amount after fee must be greater than 0")
	}

	withdrawNo, err := s.generateWithdrawNo(ctx)
	if err != nil {
		return nil, err
	}

	row := model.PromotionAgentWithdraw{
		WithdrawNo: withdrawNo,
		AgentID:    int64(agentID),
		Type:       typ,
		Amount:     amount,
		Fee:        fee,
		RealAmount: realAmount,
		Status:     model.WithdrawStatusPending,
		Memo:       strings.TrimSpace(r.memo),
	}

	// 免审核判定仅对银行卡 / 钱包生效且额度需大于 0；平台币提现取消免审核直发，一律进入待审核
	auditFree := typ != model.WithdrawTypeCoin && rule.AuditFreeBank > 0 && amount <= rule.AuditFreeBank
	if auditFree {
		row.Status = model.WithdrawStatusPaid
		row.AuditFree = true
	}

	// 收款信息取申请时的快照：银行卡 / 钱包优先用本次提交并落库的信息，未提交时回退后台已维护账号；
	// 平台币未指定 user_id 时默认取代理绑定的平台用户，选定后须是状态正常的普通用户或主播
	switch typ {
	case model.WithdrawTypeBank:
		payment, perr := s.resolveBankPayment(ctx, int64(agentID), r.bank)
		if perr != nil {
			return nil, perr
		}
		row.PayeeName = payment.PayeeName
		row.Account = payment.Account
		row.BankName = payment.BankName
	case model.WithdrawTypeWallet:
		payment, perr := s.resolveWalletPayment(ctx, int64(agentID), r.wallet)
		if perr != nil {
			return nil, perr
		}
		row.Currency = payment.Currency
		row.Address = payment.Address
	case model.WithdrawTypeCoin:
		user, uerr := s.resolveCoinTarget(ctx, agentID, userID)
		if uerr != nil {
			return nil, uerr
		}
		row.UserID = int64(user.ID)
		row.UserNickname = user.Nickname
	}

	balanceAfter, err := s.freeze(ctx, &row, auditFree)
	if err != nil {
		return nil, err
	}

	created := row.CreatedAt
	createdAt := ""
	if created != nil {
		createdAt = created.Format("2006-01-02 15:04:05")
	}
	return &dto.WithdrawApplyResponse{
		ID:           row.ID,
		WithdrawNo:   row.WithdrawNo,
		Type:         row.Type,
		Amount:       row.Amount,
		Fee:          row.Fee,
		RealAmount:   row.RealAmount,
		Status:       row.Status,
		AuditFree:    row.AuditFree,
		BalanceAfter: balanceAfter,
		CreatedAt:    createdAt,
	}, nil
}

// ListByAgent 代理端提现历史，代理 ID 由登录会话恒定限定，按主键倒序分页；
// 类型 / 状态 / 日期为可选过滤，空值与未知档位均不过滤
func (s *PromotionAgentWithdrawService) ListByAgent(ctx context.Context, agentID uint, req dto.WithdrawListRequest) ([]model.PromotionAgentWithdraw, int64, error) {
	wheres := []service.Where{{Field: "agent_id", Operator: "eq", Value: agentID}}
	if typ := strings.TrimSpace(req.Type); typ != "" {
		wheres = append(wheres, service.Where{Field: "type", Operator: "eq", Value: typ})
	}
	if status, ok := withdrawFilterStatus(req.Status); ok {
		wheres = append(wheres, service.Where{Field: "status", Operator: "eq", Value: status})
	}
	if from, to, ok := withdrawFilterRange(req.Date, time.Now()); ok {
		wheres = append(wheres,
			service.Where{Field: "created_at", Operator: "egt", Value: from},
			service.Where{Field: "created_at", Operator: "lt", Value: to},
		)
	}

	opts := service.Options{
		Wheres:    []service.WhereGroup{{Wheres: wheres}},
		SortField: "id",
		SortOrder: "desc",
		Page:      req.Page,
		Limit:     req.Limit,
	}

	list, err := s.IService.List(ctx, opts)
	if err != nil {
		return nil, 0, err
	}
	total, err := s.IService.Count(ctx, opts)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

// withdrawFilterStatus 状态档位 → 提现单状态：applying=申请中（待审核）、success=成功（已到账）、
// failed=失败（到账异常）、rejected=拒绝（已驳回）；处理中为发放途中的瞬时态，不单列档位
func withdrawFilterStatus(status string) (int8, bool) {
	switch strings.TrimSpace(status) {
	case "applying":
		return model.WithdrawStatusPending, true
	case "success":
		return model.WithdrawStatusPaid, true
	case "failed":
		return model.WithdrawStatusFailed, true
	case "rejected":
		return model.WithdrawStatusReject, true
	default:
		return 0, false
	}
}

// withdrawFilterRange 日期档位 → 申请时间的 [起, 止) 区间，以服务端本地时区的自然月为界：
// current_month=本月一号零点起，last_month=上月一号零点至本月一号零点，
// recent_3months=两个月前一号零点起（含本月的三个自然月）
func withdrawFilterRange(date string, now time.Time) (time.Time, time.Time, bool) {
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	switch strings.TrimSpace(date) {
	case "current_month":
		return monthStart, monthStart.AddDate(0, 1, 0), true
	case "last_month":
		return monthStart.AddDate(0, -1, 0), monthStart, true
	case "recent_3months":
		return monthStart.AddDate(0, -2, 0), monthStart.AddDate(0, 1, 0), true
	default:
		return time.Time{}, time.Time{}, false
	}
}

// resolveBankPayment 银行卡收款信息快照：本次申请提交了则校验完整、按 (代理, 方式) 落库并以提交内容为快照，
// 未提交时回退后台已维护账号。账号写入独立于单据资金事务：后续冻结失败时账号已更新，不随单回滚
func (s *PromotionAgentWithdrawService) resolveBankPayment(ctx context.Context, agentID int64, in *dto.AgentPaymentBank) (*model.PromotionAgentPayment, error) {
	if in == nil {
		return s.agentPayment(ctx, agentID, model.PaymentTypeBank)
	}
	payee := strings.TrimSpace(in.PayeeName)
	account := strings.TrimSpace(in.Account)
	bankName := strings.TrimSpace(in.BankName)
	if payee == "" || account == "" || bankName == "" {
		return nil, errors.New("bank withdrawal requires payee name, account number and bank name")
	}
	row := &model.PromotionAgentPayment{
		AgentID:   agentID,
		Type:      model.PaymentTypeBank,
		PayeeName: payee,
		Account:   account,
		BankName:  bankName,
	}
	if err := upsertAgentPayment(ctx, s.paymentRepo.DB().WithContext(ctx), row, []string{"payee_name", "account", "bank_name", "updated_at"}); err != nil {
		return nil, err
	}
	return row, nil
}

// resolveWalletPayment 钱包收款信息快照，口径与 resolveBankPayment 一致
func (s *PromotionAgentWithdrawService) resolveWalletPayment(ctx context.Context, agentID int64, in *dto.AgentPaymentWallet) (*model.PromotionAgentPayment, error) {
	if in == nil {
		return s.agentPayment(ctx, agentID, model.PaymentTypeWallet)
	}
	currency := strings.TrimSpace(in.Currency)
	address := strings.TrimSpace(in.Address)
	if currency == "" || address == "" {
		return nil, errors.New("wallet withdrawal requires currency and address")
	}
	row := &model.PromotionAgentPayment{
		AgentID:  agentID,
		Type:     model.PaymentTypeWallet,
		Currency: currency,
		Address:  address,
	}
	if err := upsertAgentPayment(ctx, s.paymentRepo.DB().WithContext(ctx), row, []string{"currency", "address", "updated_at"}); err != nil {
		return nil, err
	}
	return row, nil
}

// agentPayment 取代理指定方式的收款账号，未维护或信息不完整时返回可读错误
func (s *PromotionAgentWithdrawService) agentPayment(ctx context.Context, agentID int64, typ string) (*model.PromotionAgentPayment, error) {
	payment, err := gorm.G[model.PromotionAgentPayment](s.paymentRepo.DB()).
		Where("agent_id = ? AND type = ?", agentID, typ).
		First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("this agent has no %s payment account, please add it in promotion agents first", paymentTypeName(typ))
		}
		return nil, err
	}

	if typ == model.PaymentTypeBank {
		if strings.TrimSpace(payment.PayeeName) == "" || strings.TrimSpace(payment.Account) == "" || strings.TrimSpace(payment.BankName) == "" {
			return nil, errors.New("bank payment account is incomplete, please complete it in promotion agents first")
		}
	} else if strings.TrimSpace(payment.Currency) == "" || strings.TrimSpace(payment.Address) == "" {
		return nil, errors.New("wallet payment account is incomplete, please complete it in promotion agents first")
	}
	return &payment, nil
}

// generateWithdrawNo 生成「TX + 时间 + 6 位数字」的提现单号，代理提现表内碰撞重试设上限避免死循环
func (s *PromotionAgentWithdrawService) generateWithdrawNo(ctx context.Context) (string, error) {
	for i := 0; i < 20; i++ {
		candidate := fmt.Sprintf("%s%s%06d", withdrawNoPrefix, time.Now().Format("20060102150405"), random.Int(0, 1000000))
		count, err := gorm.G[model.PromotionAgentWithdraw](s.repo.DB()).
			Where("withdraw_no = ?", candidate).Count(ctx, "id")
		if err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
	return "", errors.New("failed to generate withdrawal number, please retry")
}

// AssertAgentsVisible 校验目标代理是否全部在当前管理员的数据权限范围内（代理以 code 列即业务员编码归属），
// 供后台代操作提现前拦截；口径复用业务员服务的可见业务员集合，与代理列表完全一致
func (s *PromotionAgentWithdrawService) AssertAgentsVisible(ctx context.Context, adminID uint, pks []string) error {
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

	count, err := gorm.G[model.PromotionAgent](s.agentRepo.DB()).
		Where("id IN ?", pks).Where("code IN ?", codes).Count(ctx, "id")
	if err != nil {
		return err
	}
	if count != int64(len(pks)) {
		return errors.New("agent not found or no permission")
	}
	return nil
}

// AssertWithdrawsVisible 校验提现单是否全部在当前管理员可见范围内（按单内代理标识快照 agent_name 即业务员编码判定），
// 供后台审核前拦截；与列表的数据权限口径完全一致
func (s *PromotionAgentWithdrawService) AssertWithdrawsVisible(ctx context.Context, adminID uint, pks []string) error {
	codes, err := s.channelSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return err
	}
	if codes == nil {
		return nil
	}

	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return errors.New("missing withdrawal ID")
	}
	if len(codes) == 0 {
		return errors.New("no permission to operate this withdrawal")
	}

	count, err := gorm.G[model.PromotionAgentWithdraw](s.repo.DB()).
		Where("id IN ?", pks).Where("agent_name IN ?", codes).Count(ctx, "id")
	if err != nil {
		return err
	}
	if count != int64(len(pks)) {
		return errors.New("withdrawal not found or no permission")
	}
	return nil
}

// Audit 后台审核提现单：approve 通过并执行到账、reject 驳回并退回冻结金额、retry 重发平台币到账
func (s *PromotionAgentWithdrawService) Audit(ctx context.Context, pk string, req dto.WithdrawAuditRequest, adminID uint) error {
	pk = strings.TrimSpace(pk)
	if pk == "" {
		return errors.New("missing withdrawal ID")
	}
	if err := s.AssertWithdrawsVisible(ctx, adminID, []string{pk}); err != nil {
		return err
	}

	remark := strings.TrimSpace(req.Remark)
	switch strings.TrimSpace(req.Action) {
	case WithdrawActionApprove:
		return s.settle(ctx, pk, remark, adminID, false)
	case WithdrawActionRetry:
		return s.settle(ctx, pk, remark, adminID, true)
	case WithdrawActionReject:
		if remark == "" {
			return errors.New("rejection reason is required")
		}
		return s.reject(ctx, pk, remark, adminID)
	default:
		return errors.New("unsupported review action")
	}
}

// settle 执行到账：先在持锁事务内把单据占位为「处理中」，再推进到账状态，
// 使同一单的并发审核在主库行锁上串行化，避免双重处理。
// 口径与业务员 settle 一致：approve 只从「待审核」进入，retry 只从「到账异常」进入，
// 「处理中」仅在占位超时后才允许接手
func (s *PromotionAgentWithdrawService) settle(ctx context.Context, pk, remark string, adminID uint, retryOnly bool) error {
	var row model.PromotionAgentWithdraw
	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		loaded, lerr := lockAgentWithdraw(ctx, tx, pk)
		if lerr != nil {
			return lerr
		}

		if !withdrawAuditable(loaded.Status) {
			return errors.New("this withdrawal has been reviewed, no duplicate action needed")
		}
		if retryOnly && loaded.Status == model.WithdrawStatusPending {
			return errors.New("this withdrawal is not in receipt-exception state, no resend needed")
		}
		if !retryOnly && loaded.Status == model.WithdrawStatusFailed {
			return errors.New("this withdrawal is already in receipt-exception state, please use resend")
		}
		if loaded.Status == model.WithdrawStatusProcessing && !withdrawProcessingStale(loaded.UpdatedAt) {
			return errors.New("this withdrawal is being processed, please refresh and try again later")
		}

		// 占位推进：与上面的校验同处一个持锁事务，原状态条件保证只有一方能拿到处理权
		if _, uerr := gorm.G[model.PromotionAgentWithdraw](tx).
			Where("id = ? AND status = ?", pk, loaded.Status).
			Set(
				clause.Assignment{Column: clause.Column{Name: "status"}, Value: model.WithdrawStatusProcessing},
				clause.Assignment{Column: clause.Column{Name: "updated_at"}, Value: time.Now()},
			).Update(ctx); uerr != nil {
			return uerr
		}

		row = *loaded
		return nil
	})
	if err != nil {
		return err
	}

	// 状态推进单独限时，避免单据长时间停留在处理中态
	settleCtx, cancel := context.WithTimeout(ctx, withdrawSettleTimeout)
	defer cancel()

	// 到账仅推进状态：不再在 stats 端执行业务库加币，平台币加币由业务系统按单据自行处理；
	// 银行卡 / 钱包同样无跨库动作，占位后直接推进状态
	updated, err := s.markPaid(settleCtx, row.ID, remark, adminID)
	if err != nil {
		return err
	}
	if !updated {
		return errors.New("withdrawal status has changed, please refresh and retry")
	}
	return nil
}

// reject 驳回提现单：状态置为已驳回，并在同一事务内把冻结金额退回代理余额、写一条正向收益变动日志。
// 允许从「待审核 / 到账异常 / 已超时的处理中」驳回；平台币一律先校验业务库是否已实际加币，
// 已加币则拒绝驳回（避免既拿到平台币又退回余额），应改用重发到账收敛状态
func (s *PromotionAgentWithdrawService) reject(ctx context.Context, pk, remark string, adminID uint) error {
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockAgentWithdraw(ctx, tx, pk)
		if err != nil {
			return err
		}
		if !withdrawAuditable(row.Status) {
			return errors.New("this withdrawal has been reviewed and cannot be rejected")
		}
		if row.Status == model.WithdrawStatusProcessing && !withdrawProcessingStale(row.UpdatedAt) {
			return errors.New("this withdrawal is being processed, please refresh and try again later")
		}
		if row.Type == model.WithdrawTypeCoin {
			credited, cerr := s.coinCredited(ctx, row)
			if cerr != nil {
				return cerr
			}
			if credited {
				return errors.New("platform coins have actually arrived, please use resend to reconcile the status")
			}
		}

		affected, err := gorm.G[model.PromotionAgentWithdraw](tx).
			Where("id = ? AND status IN ?", pk, withdrawAuditableStatuses).
			Set(
				clause.Assignment{Column: clause.Column{Name: "status"}, Value: model.WithdrawStatusReject},
				clause.Assignment{Column: clause.Column{Name: "audit_remark"}, Value: remark},
				clause.Assignment{Column: clause.Column{Name: "admin_id"}, Value: adminID},
				clause.Assignment{Column: clause.Column{Name: "audited_at"}, Value: time.Now()},
			).Update(ctx)
		if err != nil {
			return err
		}
		if affected == 0 {
			return errors.New("withdrawal status has changed, please refresh and retry")
		}

		return refundAgentWithdraw(ctx, tx, row, remark, adminID)
	})
}

// refundAgentWithdraw 驳回退回：代理余额加回冻结金额并写一条正向收益变动日志
// 与驳回状态更新同处一个事务，行锁代理以保证日志中的「变更前/变更后」与真实余额一致
func refundAgentWithdraw(ctx context.Context, tx *gorm.DB, row *model.PromotionAgentWithdraw, remark string, adminID uint) error {
	var agent model.PromotionAgent
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&agent, "id = ?", row.AgentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("owning agent not found, cannot refund withdrawal amount")
		}
		return err
	}

	before := agent.Balance
	after := roundMoney(before + row.Amount)

	asgs := []clause.Assigner{
		clause.Assignment{Column: clause.Column{Name: "balance"}, Value: gorm.Expr("COALESCE(balance, 0) + ?", row.Amount)},
	}
	if _, err := gorm.G[model.PromotionAgent](tx).Where("id = ?", agent.ID).Set(asgs...).Update(ctx); err != nil {
		return fmt.Errorf("refund withdrawal amount to agent %d: %w", agent.ID, err)
	}

	operator := int64(adminID)
	// memo 列为 varchar(255)，而审核原因最长可达 255 字符，拼接前先截断避免整笔驳回因写日志失败而回滚
	memo := fmt.Sprintf("提现驳回退回：%s（%s）", row.WithdrawNo, clampRunes(remark, 180))
	log := model.PromotionAgentBalancelog{
		AgentID: row.AgentID,
		Amount:  row.Amount,
		Before:  before,
		After:   after,
		Memo:    &memo,
		AdminID: &operator,
	}
	if err := gorm.G[model.PromotionAgentBalancelog](tx).Create(ctx, &log); err != nil {
		return fmt.Errorf("write withdrawal refund log: %w", err)
	}
	return nil
}

// freeze 冻结扣减：行锁代理校验状态与余额，扣减 balance、补齐单据归属快照并落单，
// 同时写一条负数收益变动日志，全部在同一事务内完成；返回扣减后的余额
func (s *PromotionAgentWithdrawService) freeze(ctx context.Context, row *model.PromotionAgentWithdraw, auditFree bool) (float64, error) {
	var balanceAfter float64
	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var agent model.PromotionAgent
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&agent, "id = ?", row.AgentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("agent not found")
			}
			return err
		}
		if !agent.Status {
			return errors.New("agent is disabled and cannot initiate withdrawal")
		}
		if agent.Balance < row.Amount {
			return fmt.Errorf("insufficient withdrawable balance, current balance %.2f", agent.Balance)
		}

		balanceAfter = roundMoney(agent.Balance - row.Amount)
		if _, err := gorm.G[model.PromotionAgent](tx).
			Where("id = ?", agent.ID).
			Set(clause.Assignment{Column: clause.Column{Name: "balance"}, Value: balanceAfter}).
			Update(ctx); err != nil {
			return fmt.Errorf("deduct withdrawal balance for agent %d: %w", agent.ID, err)
		}

		// 归属与代理名称取扣减时的快照，代理后续改绑业务部门不影响历史单据的数据权限归属；
		// agent.Code 即代理展示标识，同样落快照，使后台展示口径与按 ID 过滤的口径不会因代理改绑而分叉
		row.AgentName = agent.Code
		// 代理记录上的 company_id / promoter_id 无维护入口，归属以 code 关联的业务员为准（与代理列表同一口径），
		// 关联不到业务员时回退代理记录自身的归属字段
		row.CompanyID, row.PromoterID = agent.CompanyID, agent.PromoterID
		if agent.Code != "" {
			if channel, cerr := gorm.G[model.PromotionChannel](tx).Where("code = ?", agent.Code).First(ctx); cerr == nil {
				row.CompanyID, row.PromoterID = channel.CompanyID, channel.PromoterID
			}
		}
		row.CompanyName, row.PromoterName = promotionOwnerNames(ctx, tx, row.CompanyID, row.PromoterID)

		if auditFree {
			auditedAt := time.Now()
			row.AuditedAt = &auditedAt
		}
		if err := gorm.G[model.PromotionAgentWithdraw](tx).Create(ctx, row); err != nil {
			return fmt.Errorf("write withdrawal: %w", err)
		}

		memo := fmt.Sprintf("提现冻结：%s（%s）", row.WithdrawNo, withdrawTypeName(row.Type))
		bLog := model.PromotionAgentBalancelog{
			AgentID: row.AgentID,
			Amount:  -row.Amount,
			Before:  agent.Balance,
			After:   balanceAfter,
			Memo:    &memo,
		}
		if err := gorm.G[model.PromotionAgentBalancelog](tx).Create(ctx, &bLog); err != nil {
			return fmt.Errorf("write withdrawal freeze log: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return balanceAfter, nil
}

// markPaid 把处于「处理中」的单据置为已到账，原状态条件兜住中途被他人接手的异常情形；返回是否命中更新
func (s *PromotionAgentWithdrawService) markPaid(ctx context.Context, id uint, remark string, adminID uint) (bool, error) {
	asgs := []clause.Assigner{
		clause.Assignment{Column: clause.Column{Name: "status"}, Value: model.WithdrawStatusPaid},
		clause.Assignment{Column: clause.Column{Name: "admin_id"}, Value: adminID},
		clause.Assignment{Column: clause.Column{Name: "audited_at"}, Value: time.Now()},
		clause.Assignment{Column: clause.Column{Name: "updated_at"}, Value: time.Now()},
	}
	if remark != "" {
		asgs = append(asgs, clause.Assignment{Column: clause.Column{Name: "audit_remark"}, Value: clampRunes(remark, 255)})
	}

	affected, err := gorm.G[model.PromotionAgentWithdraw](s.repo.DB().WithContext(ctx)).
		Where("id = ? AND status = ?", id, model.WithdrawStatusProcessing).
		Set(asgs...).
		Update(ctx)
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// coinCredited 检查平台币是否已实际发放（按含单号的资金明细判定），供驳回前的防重复动作使用，
// 覆盖旧流程下已加币但单据状态未收敛的历史单
func (s *PromotionAgentWithdrawService) coinCredited(ctx context.Context, row *model.PromotionAgentWithdraw) (bool, error) {
	if row.Type != model.WithdrawTypeCoin || row.UserID <= 0 {
		return false, nil
	}
	db, err := s.bizDB()
	if err != nil {
		return false, err
	}
	count, err := gorm.G[biz.UserBusinessLog](db.WithContext(ctx)).
		Where("user_id = ? AND comment = ?", uint(row.UserID), coinLogCommentPrefixAgent+row.WithdrawNo).
		Count(ctx, "id")
	if err != nil {
		return false, fmt.Errorf("verify platform coin receipt records: %w", err)
	}
	return count > 0, nil
}

// SearchCoinUsers 平台币提现的目标用户检索：返回状态正常的普通用户与主播，
// 键值同时按用户 ID 与昵称模糊匹配，最多 coinSearchLimit 条（与业务员口径一致）
func (s *PromotionAgentWithdrawService) SearchCoinUsers(ctx context.Context, keyword string) ([]dto.WithdrawUserOption, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("please enter user ID or nickname")
	}
	db, err := s.bizDB()
	if err != nil {
		return nil, err
	}

	likeArg := keyword
	if !strings.Contains(likeArg, "%") {
		likeArg = "%" + likeArg + "%"
	}

	idCol := repository.LikeTextCol("id", db.Dialector.Name())
	users, err := gorm.G[biz.User](db).
		Where("status = ? AND type IN ?", biz.UserStatusNormal, coinUserTypes).
		Where(clause.OrConditions{Exprs: []clause.Expression{
			gorm.Expr(idCol+" LIKE ?", likeArg),
			gorm.Expr("nickname LIKE ?", likeArg),
		}}).
		Order("id DESC").Limit(coinSearchLimit).Find(ctx)
	if err != nil {
		return nil, err
	}

	options := make([]dto.WithdrawUserOption, 0, len(users))
	for _, u := range users {
		options = append(options, dto.WithdrawUserOption{ID: u.ID, Nickname: u.Nickname})
	}
	return options, nil
}

// resolveCoinTarget 解析平台币到账对象：申请提交了 user_id 则按提交值使用，
// 未提交时回退代理绑定的平台用户；两者皆无则拒绝，选定结果仍须通过 coinTargetUser 校验
func (s *PromotionAgentWithdrawService) resolveCoinTarget(ctx context.Context, agentID uint, userID int64) (*biz.User, error) {
	if userID <= 0 {
		agent, err := s.agentRepo.Get(ctx, repository.Options{
			PrimaryKeyValue: strconv.FormatUint(uint64(agentID), 10),
		})
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errors.New("agent not found")
			}
			return nil, err
		}
		userID = agent.UserID
	}
	if userID <= 0 {
		return nil, errors.New("please select the platform coin recipient user or bind one to the agent")
	}
	return s.coinTargetUser(ctx, userID)
}

// coinTargetUser 校验平台币提现的目标用户：状态正常的普通用户或主播
func (s *PromotionAgentWithdrawService) coinTargetUser(ctx context.Context, userID int64) (*biz.User, error) {
	if userID <= 0 {
		return nil, errors.New("please select the platform coin recipient user")
	}
	db, err := s.bizDB()
	if err != nil {
		return nil, err
	}

	user, err := gorm.G[biz.User](db.WithContext(ctx)).Where("id = ?", userID).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("withdrawal user not found")
		}
		return nil, err
	}
	if user.Status != biz.UserStatusNormal {
		return nil, errors.New("withdrawal user is banned")
	}
	if !slices.Contains(coinUserTypes, user.Type) {
		return nil, errors.New("withdrawal user identity cannot receive platform coins")
	}
	return &user, nil
}

// bizDB 取业务库实例，未配置时返回错误（避免回落到主库查错表）
func (s *PromotionAgentWithdrawService) bizDB() (*gorm.DB, error) {
	db := database.ExtraDB(repoUser.ExtraDBName)
	if db == nil {
		return nil, fmt.Errorf("business database %s is not configured, cannot process platform coin withdrawal", repoUser.ExtraDBName)
	}
	return db, nil
}

// lockAgentWithdraw 以 FOR UPDATE 锁读取代理提现单，泛型 API 未暴露 Clauses，此处使用传统 API
func lockAgentWithdraw(ctx context.Context, tx *gorm.DB, pk string) (*model.PromotionAgentWithdraw, error) {
	var row model.PromotionAgentWithdraw
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&row, "id = ?", pk).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("withdrawal not found")
		}
		return nil, err
	}
	return &row, nil
}
