package promotion

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 提现规则在推广分组配置表中的变量名
// 免审核额度沿用既有两项：audit_free_amount（银行卡 / 钱包）、audit_free_gs_amount（平台币）
const (
	configKeyWithdrawMinAmount = "withdraw_min_amount"
	configKeyWithdrawFeeRate   = "withdraw_fee_rate"
	configKeyAuditFreeAmount   = "audit_free_amount"
	configKeyAuditFreeGsAmount = "audit_free_gs_amount"
)

// 提现审核动作
const (
	WithdrawActionApprove = "approve" // 通过
	WithdrawActionReject  = "reject"  // 驳回
	WithdrawActionRetry   = "retry"   // 重发到账（仅平台币且状态为到账异常）
)

// coinLogCommentPrefix 平台币到账写业务库资金明细的备注前缀，内含提现单号；
// 重发到账时据此判重，保证同一单不会二次加币
const coinLogCommentPrefix = "渠道提现到账："

// withdrawNoPrefix 提现单号前缀，单号格式：TX + yyyyMMddHHmmss + 6 位数字
const withdrawNoPrefix = "TX"

// coinSearchLimit 平台币目标用户检索的返回上限，仅用于前端下拉候选
const coinSearchLimit = 20

// coinUserTypes 平台币提现允许的目标用户类型：普通用户与主播（剔除 robot）
var coinUserTypes = []int{biz.UserTypeUser, biz.UserTypeAnchor}

// PromotionWithdrawService 渠道提现服务：渠道端申请 / 历史，后台列表与状态审核
//
// 资金口径：
//   - 申请即冻结：提交时同事务扣减渠道余额并写一条负数收益变动日志，驳回时原额退回；
//   - 免审核：申请金额不超过对应方式的免审核额度即直接置为已到账，额度为 0 或未配置一律走人工审核；
//   - 平台币到账需写业务库，跨库无法与主库同事务，故先执行加币（按单号幂等），成功后再置为已到账，
//     失败落「到账异常」，后台可重发到账或驳回退回
type PromotionWithdrawService struct {
	service.IService[model.PromotionWithdraw]
	repo        *repoPromotion.PromotionWithdrawRepository
	channelRepo *repoPromotion.PromotionChannelRepository
	// 收款账号、收益变动日志、配置等仓储无状态（统一基于全局 db），在构造内自行装配
	paymentRepo *repoPromotion.PromotionChannelPaymentRepository
	balanceRepo *repoPromotion.PromotionBalancelogRepository
	configRepo  *repoCommon.ConfigRepository
	// 业务库仓储：平台币提现的目标用户校验与加币、写资金明细
	userRepo    *repoUser.UserRepository
	userLogRepo *repoUser.UserBusinessLogRepository
	// 渠道服务提供数据权限口径：提现单归属沿渠道的业务员判定
	channelSvc *PromotionChannelService
}

// NewPromotionWithdrawService 创建渠道提现服务实例
func NewPromotionWithdrawService(
	repo *repoPromotion.PromotionWithdrawRepository,
	channelRepo *repoPromotion.PromotionChannelRepository,
) *PromotionWithdrawService {
	return &PromotionWithdrawService{
		IService:    service.NewService(repo),
		repo:        repo,
		channelRepo: channelRepo,
		paymentRepo: repoPromotion.NewPromotionChannelPaymentRepository(),
		balanceRepo: repoPromotion.NewPromotionBalancelogRepository(),
		configRepo:  repoCommon.NewConfigRepository(),
		userRepo:    repoUser.NewUserRepository(),
		userLogRepo: repoUser.NewUserBusinessLogRepository(),
		channelSvc:  NewPromotionChannelService(channelRepo),
	}
}

// withdrawRule 提现规则快照，全部取自推广分组配置，缺失或非法一律按零值处理
type withdrawRule struct {
	MinAmount     float64 // 单笔最低提现金额，0 表示不设下限
	FeeRate       float64 // 手续费百分比，0 表示不收手续费
	AuditFreeBank float64 // 银行卡 / 钱包免审核额度
	AuditFreeCoin float64 // 平台币免审核额度
}

// Rule 渠道端提现须知：规则 + 当前可提现余额 + 已维护的收款账号 + 绑定的平台用户
func (s *PromotionWithdrawService) Rule(ctx context.Context, channelID uint) (*dto.WithdrawRule, error) {
	channel, err := s.channelRepo.Get(ctx, repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(channelID), 10),
	})
	if err != nil {
		return nil, err
	}

	rule, err := s.loadRule(ctx)
	if err != nil {
		return nil, err
	}

	payments, err := gorm.G[model.PromotionChannelPayment](s.paymentRepo.DB()).
		Where("channel_id = ?", channelID).
		Order("type").
		Find(ctx)
	if err != nil {
		return nil, err
	}

	return &dto.WithdrawRule{
		Balance:         channel.Balance,
		MinAmount:       rule.MinAmount,
		FeeRate:         rule.FeeRate,
		AuditFreeAmount: rule.AuditFreeBank,
		AuditFreeCoin:   rule.AuditFreeCoin,
		Payments:        payments,
		CoinUserID:      channel.UserID,
	}, nil
}

// Apply 渠道端提交提现申请：校验方式与额度、取收款信息快照，
// 在同一事务内冻结扣减余额并落单，命中免审核额度时直接置为已到账（平台币随后执行加币）
func (s *PromotionWithdrawService) Apply(ctx context.Context, channelID uint, req dto.WithdrawApplyRequest) (*dto.WithdrawApplyResponse, error) {
	typ := strings.TrimSpace(req.Type)
	if !isWithdrawType(typ) {
		return nil, errors.New("提现方式不支持")
	}

	amount := roundMoney(req.Amount)
	if amount <= 0 {
		return nil, errors.New("提现金额必须大于 0")
	}

	rule, err := s.loadRule(ctx)
	if err != nil {
		return nil, err
	}
	if rule.MinAmount > 0 && amount < rule.MinAmount {
		return nil, fmt.Errorf("单笔提现金额不得低于 %.2f", rule.MinAmount)
	}

	fee := roundMoney(amount * rule.FeeRate / 100)
	realAmount := roundMoney(amount - fee)
	if realAmount <= 0 {
		return nil, errors.New("扣除手续费后实际到账金额必须大于 0")
	}

	withdrawNo, err := s.generateWithdrawNo(ctx)
	if err != nil {
		return nil, err
	}

	row := model.PromotionWithdraw{
		WithdrawNo: withdrawNo,
		ChannelID:  int64(channelID),
		Type:       typ,
		Amount:     amount,
		Fee:        fee,
		RealAmount: realAmount,
		Status:     model.WithdrawStatusPending,
		Memo:       strings.TrimSpace(req.Memo),
	}

	// 免审核判定：额度需大于 0，平台币与其他方式分别取各自配置
	threshold := rule.AuditFreeBank
	if typ == model.WithdrawTypeCoin {
		threshold = rule.AuditFreeCoin
	}
	auditFree := threshold > 0 && amount <= threshold
	if auditFree {
		row.Status = model.WithdrawStatusPaid
		row.AuditFree = true
	}

	// 收款信息取申请时的快照：银行卡 / 钱包必须已有后台维护的账号，平台币须是本渠道名下用户
	switch typ {
	case model.WithdrawTypeBank:
		payment, perr := s.channelPayment(ctx, channelID, model.PaymentTypeBank)
		if perr != nil {
			return nil, perr
		}
		row.PayeeName = payment.PayeeName
		row.Account = payment.Account
		row.BankName = payment.BankName
	case model.WithdrawTypeWallet:
		payment, perr := s.channelPayment(ctx, channelID, model.PaymentTypeWallet)
		if perr != nil {
			return nil, perr
		}
		row.Currency = payment.Currency
		row.Address = payment.Address
	case model.WithdrawTypeCoin:
		user, uerr := s.coinTargetUser(ctx, channelID, req.UserID)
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

	// 免审核的平台币提现即时到账，业务库写入失败则回落「到账异常」，可在后台重发
	if auditFree && typ == model.WithdrawTypeCoin {
		if cerr := s.creditCoin(ctx, &row, 0); cerr != nil {
			s.markFailed(ctx, row.ID, cerr.Error())
			return nil, fmt.Errorf("平台币到账失败，已转为到账异常待处理: %w", cerr)
		}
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

// ListByChannel 渠道端提现历史，渠道 ID 由登录会话恒定限定，按主键倒序分页
func (s *PromotionWithdrawService) ListByChannel(ctx context.Context, channelID uint, page, limit int) ([]model.PromotionWithdraw, int64, error) {
	opts := service.Options{
		Wheres: []service.WhereGroup{{
			Wheres: []service.Where{{Field: "channel_id", Operator: "eq", Value: channelID}},
		}},
		SortField: "id",
		SortOrder: "desc",
		Page:      page,
		Limit:     limit,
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

// SearchCoinUsers 平台币提现的目标用户检索：仅返回本渠道名下、状态正常的普通用户与主播，
// 纯数字按键值精确命中用户 ID，否则按昵称模糊匹配
func (s *PromotionWithdrawService) SearchCoinUsers(ctx context.Context, channelID uint, keyword string) ([]dto.WithdrawUserOption, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("请输入用户 ID 或昵称")
	}
	db, err := s.bizDB()
	if err != nil {
		return nil, err
	}

	code, err := s.channelCode(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if code == "" {
		return nil, errors.New("当前渠道未配置渠道编码，无法检索名下用户")
	}

	query := gorm.G[biz.User](db).
		Where("channel_code = ? AND status = ? AND type IN ?", code, biz.UserStatusNormal, coinUserTypes)
	if id, idErr := strconv.ParseUint(keyword, 10, 64); idErr == nil {
		query = query.Where("id = ? OR nickname LIKE ?", id, "%"+keyword+"%")
	} else {
		query = query.Where("nickname LIKE ?", "%"+keyword+"%")
	}

	users, err := query.Order("id DESC").Limit(coinSearchLimit).Find(ctx)
	if err != nil {
		return nil, err
	}

	options := make([]dto.WithdrawUserOption, 0, len(users))
	for _, u := range users {
		options = append(options, dto.WithdrawUserOption{ID: u.ID, Nickname: u.Nickname})
	}
	return options, nil
}

// AssertWithdrawsVisible 校验提现单是否全部在当前管理员可见的渠道范围内（按单内业务员快照判定），
// 供后台审核等写操作前拦截；与渠道列表口径一致
func (s *PromotionWithdrawService) AssertWithdrawsVisible(ctx context.Context, adminID uint, pks []string) error {
	ids, unrestricted, err := s.channelSvc.visiblePromoterIDs(ctx, adminID)
	if err != nil {
		return err
	}
	if unrestricted {
		return nil
	}

	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return errors.New("缺少提现单 ID")
	}
	if len(ids) == 0 {
		return errors.New("无权操作提现单")
	}

	count, err := gorm.G[model.PromotionWithdraw](s.repo.DB()).
		Where("id IN ?", pks).
		Where("promoter_id IN ?", ids).
		Count(ctx, "id")
	if err != nil {
		return err
	}
	// 数量对不上即为目标行不存在或不在可见范围，统一按无权处理，避免借报错探测他人数据
	if count != int64(len(pks)) {
		return errors.New("提现单不存在或无权操作")
	}
	return nil
}

// Audit 后台审核提现单：approve 通过并执行到账、reject 驳回并退回冻结金额、retry 重发平台币到账
func (s *PromotionWithdrawService) Audit(ctx context.Context, pk string, req dto.WithdrawAuditRequest, adminID uint) error {
	pk = strings.TrimSpace(pk)
	if pk == "" {
		return errors.New("缺少提现单 ID")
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
			return errors.New("驳回必须填写原因")
		}
		return s.reject(ctx, pk, remark, adminID)
	default:
		return errors.New("审核动作不支持")
	}
}

// settle 执行到账：先完成资金动作（平台币加币，按单号幂等），成功后再把单据置为已到账
// 只允许从「待审核」进入；重发（retryOnly）只允许从「到账异常」进入，
// 更新语句恒定附带状态条件，避免并发审核重复处理同一单
func (s *PromotionWithdrawService) settle(ctx context.Context, pk, remark string, adminID uint, retryOnly bool) error {
	var row model.PromotionWithdraw
	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		loaded, lerr := lockWithdraw(ctx, tx, pk)
		if lerr != nil {
			return lerr
		}
		row = *loaded

		switch row.Status {
		case model.WithdrawStatusPending:
			if retryOnly {
				return errors.New("该提现单不是到账异常状态，无需重发")
			}
		case model.WithdrawStatusFailed:
			if !retryOnly {
				return errors.New("该提现单已处于到账异常状态，请使用重发到账处理")
			}
		default:
			return errors.New("该提现单已审核，无需重复操作")
		}
		if row.Type == model.WithdrawTypeCoin && !retryOnly {
			// 平台币走加币动作，状态由后续流程写入，此处不落库
			return nil
		}
		return nil
	})
	if err != nil {
		return err
	}

	// 平台币需先写业务库加币，失败即回落「到账异常」，不动渠道余额（申请时已冻结）
	if row.Type == model.WithdrawTypeCoin {
		if cerr := s.creditCoin(ctx, &row, adminID); cerr != nil {
			s.markFailed(ctx, row.ID, cerr.Error())
			return fmt.Errorf("平台币到账失败: %w", cerr)
		}
	}

	// 状态推进单独一次更新，带原状态条件兜住并发：银行卡 / 钱包在业务库外无需额外动作
	from := []int8{model.WithdrawStatusPending}
	if retryOnly {
		from = []int8{model.WithdrawStatusFailed}
	}
	updated, err := s.markPaid(ctx, row.ID, from, remark, adminID)
	if err != nil {
		return err
	}
	if !updated {
		return errors.New("提现单状态已变化，请刷新后重试")
	}
	return nil
}

// reject 驳回提现单：状态置为已驳回，并在同一事务内把冻结金额退回渠道余额、写一条正向收益变动日志
// 允许从「待审核」或「到账异常」驳回；平台币的到账异常先校验业务库是否已实际加币，
// 已加币则拒绝驳回（避免既拿到平台币又退回余额），应改用重发到账收敛状态
func (s *PromotionWithdrawService) reject(ctx context.Context, pk, remark string, adminID uint) error {
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockWithdraw(ctx, tx, pk)
		if err != nil {
			return err
		}
		if row.Status != model.WithdrawStatusPending && row.Status != model.WithdrawStatusFailed {
			return errors.New("该提现单已审核，无法驳回")
		}
		if row.Type == model.WithdrawTypeCoin && row.Status == model.WithdrawStatusFailed {
			credited, cerr := s.coinCredited(ctx, row)
			if cerr != nil {
				return cerr
			}
			if credited {
				return errors.New("该单平台币已实际到账，请使用重发到账收敛状态")
			}
		}

		res := gorm.G[model.PromotionWithdraw](tx).
			Where("id = ? AND status IN ?", pk, []int8{model.WithdrawStatusPending, model.WithdrawStatusFailed}).
			Set(
				clause.Assignment{Column: clause.Column{Name: "status"}, Value: model.WithdrawStatusReject},
				clause.Assignment{Column: clause.Column{Name: "audit_remark"}, Value: remark},
				clause.Assignment{Column: clause.Column{Name: "admin_id"}, Value: adminID},
				clause.Assignment{Column: clause.Column{Name: "audited_at"}, Value: time.Now()},
			)
		affected, err := res.Update(ctx)
		if err != nil {
			return err
		}
		if affected == 0 {
			return errors.New("提现单状态已变化，请刷新后重试")
		}

		return refundWithdraw(ctx, tx, s.balanceRepo.DB(), row, remark, adminID)
	})
}

// refundWithdraw 驳回退回：渠道余额加回冻结金额并写一条正向收益变动日志
// 与驳回状态更新同处一个事务，行锁渠道以保证日志中的「变更前/变更后」与真实余额一致
func refundWithdraw(ctx context.Context, tx *gorm.DB, _ *gorm.DB, row *model.PromotionWithdraw, remark string, adminID uint) error {
	var channel model.PromotionChannel
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&channel, "id = ?", row.ChannelID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("所属渠道不存在，无法退回提现金额")
		}
		return err
	}

	before := channel.Balance
	after := roundMoney(before + row.Amount)

	asgs := []clause.Assigner{
		clause.Assignment{Column: clause.Column{Name: "balance"}, Value: gorm.Expr("COALESCE(balance, 0) + ?", row.Amount)},
	}
	if _, err := gorm.G[model.PromotionChannel](tx).Where("id = ?", channel.ID).Set(asgs...).Update(ctx); err != nil {
		return fmt.Errorf("退回渠道 %d 提现金额: %w", channel.ID, err)
	}

	operator := int64(adminID)
	now := time.Now().Unix()
	memo := fmt.Sprintf("提现驳回退回：%s（%s）", row.WithdrawNo, remark)
	log := model.PromotionBalancelog{
		ChannelID:  row.ChannelID,
		Amount:     row.Amount,
		Before:     before,
		After:      after,
		Memo:       &memo,
		AdminID:    &operator,
		Createtime: &now,
	}
	if err := gorm.G[model.PromotionBalancelog](tx).Create(ctx, &log); err != nil {
		return fmt.Errorf("写入提现退回日志: %w", err)
	}
	return nil
}

// freeze 冻结扣减：行锁渠道校验状态与余额，扣减 balance、补齐单据归属快照并落单，
// 同时写一条负数收益变动日志，全部在同一事务内完成；返回扣减后的余额
func (s *PromotionWithdrawService) freeze(ctx context.Context, row *model.PromotionWithdraw, auditFree bool) (float64, error) {
	var balanceAfter float64
	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var channel model.PromotionChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&channel, "id = ?", row.ChannelID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("渠道不存在")
			}
			return err
		}
		if !channel.Status {
			return errors.New("渠道已禁用，无法申请提现")
		}
		if channel.Balance < row.Amount {
			return fmt.Errorf("可提现余额不足，当前余额 %.2f", channel.Balance)
		}

		balanceAfter = roundMoney(channel.Balance - row.Amount)
		if _, err := gorm.G[model.PromotionChannel](tx).
			Where("id = ?", channel.ID).
			Set(clause.Assignment{Column: clause.Column{Name: "balance"}, Value: balanceAfter}).
			Update(ctx); err != nil {
			return fmt.Errorf("扣减渠道 %d 提现余额: %w", channel.ID, err)
		}

		// 归属与渠道名称取扣减时的快照，渠道后续改绑业务员不影响历史单据的数据权限归属
		row.ChannelName = channel.Name
		row.CompanyID = channel.CompanyID
		row.PromoterID = channel.PromoterID

		if auditFree {
			auditedAt := time.Now()
			row.AuditedAt = &auditedAt
		}
		if err := gorm.G[model.PromotionWithdraw](tx).Create(ctx, row); err != nil {
			return fmt.Errorf("写入提现单: %w", err)
		}

		now := time.Now().Unix()
		memo := fmt.Sprintf("提现冻结：%s（%s）", row.WithdrawNo, withdrawTypeName(row.Type))
		log := model.PromotionBalancelog{
			ChannelID:  row.ChannelID,
			Amount:     -row.Amount,
			Before:     channel.Balance,
			After:      balanceAfter,
			Memo:       &memo,
			Createtime: &now,
		}
		if err := gorm.G[model.PromotionBalancelog](tx).Create(ctx, &log); err != nil {
			return fmt.Errorf("写入提现冻结日志: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return balanceAfter, nil
}

// markPaid 把单据置为已到账，from 为允许的原状态集合；返回是否命中更新
func (s *PromotionWithdrawService) markPaid(ctx context.Context, id uint, from []int8, remark string, adminID uint) (bool, error) {
	asgs := []clause.Assigner{
		clause.Assignment{Column: clause.Column{Name: "status"}, Value: model.WithdrawStatusPaid},
		clause.Assignment{Column: clause.Column{Name: "admin_id"}, Value: adminID},
		clause.Assignment{Column: clause.Column{Name: "audited_at"}, Value: time.Now()},
	}
	if remark != "" {
		asgs = append(asgs, clause.Assignment{Column: clause.Column{Name: "audit_remark"}, Value: remark})
	}

	affected, err := gorm.G[model.PromotionWithdraw](s.repo.DB().WithContext(ctx)).
		Where("id = ? AND status IN ?", id, from).
		Set(asgs...).
		Update(ctx)
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// markFailed 把单据标记为到账异常并记录失败原因，供后台重发或驳回
func (s *PromotionWithdrawService) markFailed(ctx context.Context, id uint, reason string) {
	reason = strings.TrimSpace(reason)
	if len(reason) > 255 {
		reason = reason[:255]
	}
	if _, err := gorm.G[model.PromotionWithdraw](s.repo.DB().WithContext(ctx)).
		Where("id = ? AND status = ?", id, model.WithdrawStatusPaid).
		Set(
			clause.Assignment{Column: clause.Column{Name: "status"}, Value: model.WithdrawStatusFailed},
			clause.Assignment{Column: clause.Column{Name: "audit_remark"}, Value: reason},
		).Update(ctx); err != nil {
		// 状态回落失败仅记日志输出，单据仍在已到账态，需人工按单号核对业务库发放结果
		fmt.Printf("提现单 %d 标记到账异常失败: %v\n", id, err)
	}
}

// creditCoin 平台币提现到账：在业务库给目标用户加币并写资金明细
// 以「备注含提现单号」的明细作为幂等键，重发到账不会二次加币；与主库不同事务
func (s *PromotionWithdrawService) creditCoin(ctx context.Context, row *model.PromotionWithdraw, adminID uint) error {
	db, err := s.bizDB()
	if err != nil {
		return err
	}
	if row.UserID <= 0 {
		return errors.New("提现单缺少平台币到账用户")
	}

	comment := coinLogCommentPrefix + row.WithdrawNo
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		credited, err := gorm.G[biz.UserBusinessLog](tx).
			Where("user_id = ? AND comment = ?", uint(row.UserID), comment).
			Count(ctx, "id")
		if err != nil {
			return fmt.Errorf("校验平台币到账明细: %w", err)
		}
		if credited > 0 {
			return nil
		}

		var user biz.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&user, "id = ?", row.UserID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("目标用户不存在")
			}
			return err
		}
		if user.Status != biz.UserStatusNormal {
			return errors.New("目标用户已被封禁，无法发放平台币")
		}

		var business biz.UserBusiness
		found, err := lockBusinessByID(ctx, tx, uint(row.UserID), &business)
		if err != nil {
			return err
		}

		before := business.Amount
		after := roundMoney(before + row.RealAmount)
		if found {
			if err := tx.Model(&biz.UserBusiness{}).Where("id = ?", row.UserID).
				Update("amount", after).Error; err != nil {
				return fmt.Errorf("发放平台币失败: %w", err)
			}
		} else {
			// 业务扩展表尚无该用户记录（历史数据缺失），按零余额补建
			business.ID = uint(row.UserID)
			business.Amount = after
			if err := tx.Create(&business).Error; err != nil {
				return fmt.Errorf("发放平台币失败: %w", err)
			}
		}

		log := biz.UserBusinessLog{
			UserID:       uint(row.UserID),
			Cate:         biz.LogCateIncrease,
			From:         biz.LogFromOfficialBonus,
			OriginAmount: before,
			ChangeAmount: row.RealAmount,
			Amount:       after,
			Comment:      comment,
			AdminID:      adminID,
		}
		if err := gorm.G[biz.UserBusinessLog](tx).Create(ctx, &log); err != nil {
			return fmt.Errorf("写入平台币到账明细: %w", err)
		}
		return nil
	})
}

// coinCredited 检查平台币是否已实际发放（按含单号的资金明细判定），供驳回前的防重复动作使用
func (s *PromotionWithdrawService) coinCredited(ctx context.Context, row *model.PromotionWithdraw) (bool, error) {
	if row.Type != model.WithdrawTypeCoin || row.UserID <= 0 {
		return false, nil
	}
	db, err := s.bizDB()
	if err != nil {
		return false, err
	}
	count, err := gorm.G[biz.UserBusinessLog](db.WithContext(ctx)).
		Where("user_id = ? AND comment = ?", uint(row.UserID), coinLogCommentPrefix+row.WithdrawNo).
		Count(ctx, "id")
	if err != nil {
		return false, fmt.Errorf("校验平台币到账明细: %w", err)
	}
	return count > 0, nil
}

// loadRule 读取提现规则配置，单项缺失或不可解析按零值处理（下限不限制、不收手续费、不免审核）
func (s *PromotionWithdrawService) loadRule(ctx context.Context) (*withdrawRule, error) {
	values, err := s.configRepo.GetConfigs(ctx, []string{
		configKeyWithdrawMinAmount,
		configKeyWithdrawFeeRate,
		configKeyAuditFreeAmount,
		configKeyAuditFreeGsAmount,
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
	}, nil
}

// channelPayment 取渠道指定方式的收款账号，未维护或信息不完整时返回可读错误
func (s *PromotionWithdrawService) channelPayment(ctx context.Context, channelID uint, typ string) (*model.PromotionChannelPayment, error) {
	payment, err := gorm.G[model.PromotionChannelPayment](s.paymentRepo.DB()).
		Where("channel_id = ? AND type = ?", channelID, typ).
		First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("尚未维护%s收款账号，请联系业务员添加后再申请提现", paymentTypeName(typ))
		}
		return nil, err
	}

	if typ == model.PaymentTypeBank {
		if strings.TrimSpace(payment.PayeeName) == "" || strings.TrimSpace(payment.Account) == "" || strings.TrimSpace(payment.BankName) == "" {
			return nil, errors.New("银行卡收款账号信息不完整，请联系业务员补全后再申请提现")
		}
	} else if strings.TrimSpace(payment.Currency) == "" || strings.TrimSpace(payment.Address) == "" {
		return nil, errors.New("钱包收款账号信息不完整，请联系业务员补全后再申请提现")
	}
	return &payment, nil
}

// coinTargetUser 校验平台币提现的目标用户：必须是本渠道名下、状态正常的普通用户或主播
func (s *PromotionWithdrawService) coinTargetUser(ctx context.Context, channelID uint, userID int64) (*biz.User, error) {
	if userID <= 0 {
		return nil, errors.New("请选择平台币到账用户")
	}
	db, err := s.bizDB()
	if err != nil {
		return nil, err
	}

	code, err := s.channelCode(ctx, channelID)
	if err != nil {
		return nil, err
	}
	if code == "" {
		return nil, errors.New("当前渠道未配置渠道编码，无法校验提现用户")
	}

	user, err := gorm.G[biz.User](db.WithContext(ctx)).Where("id = ?", userID).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("提现用户不存在")
		}
		return nil, err
	}
	if user.Status != biz.UserStatusNormal {
		return nil, errors.New("提现用户已被封禁")
	}
	if !slicesContains(coinUserTypes, user.Type) {
		return nil, errors.New("提现用户身份不支持接收平台币")
	}
	if strings.TrimSpace(user.ChannelCode) != code {
		return nil, errors.New("只能提现到本渠道名下的用户")
	}
	return &user, nil
}

// channelCode 取渠道编码，作为业务库用户归属渠道的判定依据
func (s *PromotionWithdrawService) channelCode(ctx context.Context, channelID uint) (string, error) {
	channel, err := gorm.G[model.PromotionChannel](s.channelRepo.DB()).
		Select("id", "code").
		Where("id = ?", channelID).
		First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", errors.New("渠道不存在")
		}
		return "", err
	}
	return strings.TrimSpace(util.FromPtr(channel.Code)), nil
}

// bizDB 取业务库实例，未配置时返回错误（避免回落到主库查错表）
func (s *PromotionWithdrawService) bizDB() (*gorm.DB, error) {
	db := database.ExtraDB(repoUser.ExtraDBName)
	if db == nil {
		return nil, fmt.Errorf("业务库 %s 未配置，无法处理平台币提现", repoUser.ExtraDBName)
	}
	return db, nil
}

// generateWithdrawNo 生成「TX + 时间 + 6 位数字」的提现单号，碰撞重试设上限避免死循环
func (s *PromotionWithdrawService) generateWithdrawNo(ctx context.Context) (string, error) {
	for i := 0; i < 20; i++ {
		candidate := fmt.Sprintf("%s%s%06d", withdrawNoPrefix, time.Now().Format("20060102150405"), random.Int(0, 1000000))
		count, err := gorm.G[model.PromotionWithdraw](s.repo.DB()).
			Where("withdraw_no = ?", candidate).Count(ctx, "id")
		if err != nil {
			return "", err
		}
		if count == 0 {
			return candidate, nil
		}
	}
	return "", errors.New("提现单号生成失败，请重试")
}

// isWithdrawType 是否为受支持的提现方式
func isWithdrawType(typ string) bool {
	return typ == model.WithdrawTypeBank || typ == model.WithdrawTypeWallet || typ == model.WithdrawTypeCoin
}

// withdrawTypeName 提现方式的中文名，用于变动日志备注
func withdrawTypeName(typ string) string {
	switch typ {
	case model.WithdrawTypeBank:
		return "银行卡"
	case model.WithdrawTypeWallet:
		return "钱包"
	case model.WithdrawTypeCoin:
		return "平台币"
	}
	return typ
}

// paymentTypeName 收款方式的中文名
func paymentTypeName(typ string) string {
	if typ == model.PaymentTypeWallet {
		return "钱包"
	}
	return "银行卡"
}

// slicesContains 整型切片是否包含目标值
func slicesContains(list []int, v int) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// lockWithdraw 以 FOR UPDATE 锁读取提现单，泛型 API 未暴露 Clauses，此处使用传统 API
func lockWithdraw(ctx context.Context, tx *gorm.DB, pk string) (*model.PromotionWithdraw, error) {
	var row model.PromotionWithdraw
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&row, "id = ?", pk).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("提现单不存在")
		}
		return nil, err
	}
	return &row, nil
}

// lockBusinessByID 以 FOR UPDATE 锁读取业务库用户扩展行，返回是否命中记录
func lockBusinessByID(ctx context.Context, tx *gorm.DB, id uint, dest *biz.UserBusiness) (bool, error) {
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		First(dest, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
