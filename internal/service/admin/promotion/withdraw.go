package promotion

import (
	"context"
	"errors"
	"fmt"
	"log"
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

// 提现规则在推广分组配置表中的变量名
// 免审核额度沿用既有两项：audit_free_amount（银行卡 / 钱包）、audit_free_gs_amount（平台币）
const (
	configKeyWithdrawMinAmount = "withdraw_min_amount"
	configKeyWithdrawFeeRate   = "withdraw_fee_rate"
	configKeyAuditFreeAmount   = "audit_free_amount"
	configKeyAuditFreeGsAmount = "audit_free_gs_amount"
	configKeyAmountRate        = "amount_rate" // 平台币提现多送比例，仅代理端提现取用
)

// 提现审核动作
const (
	WithdrawActionApprove = "approve" // 通过
	WithdrawActionReject  = "reject"  // 驳回
	WithdrawActionRetry   = "retry"   // 重发到账（仅平台币且状态为到账异常）
)

// coinLogCommentPrefix 平台币到账写业务库资金明细的备注前缀，内含提现单号；
// 重发到账时据此判重，保证同一单不会二次加币
const coinLogCommentPrefix = "业务员提现到账："

// coinLogCommentPrefixLegacy 术语改名前写入业务库的备注前缀（旧称「渠道」）。
// 它是已落库的幂等键而非纯展示文案，历史单的判重与驳回前核对必须一并匹配，否则会重复加币
const coinLogCommentPrefixLegacy = "渠道提现到账："

// coinLogComments 组装同一提现单在业务库资金明细中可能出现的备注值（现称 + 旧称）
func coinLogComments(withdrawNo string) []string {
	return []string{coinLogCommentPrefix + withdrawNo, coinLogCommentPrefixLegacy + withdrawNo}
}

// withdrawNoPrefix 提现单号前缀，单号格式：TX + yyyyMMddHHmmss + 6 位数字
const withdrawNoPrefix = "TX"

// coinSearchLimit 平台币目标用户检索的返回上限，仅用于前端下拉候选
const coinSearchLimit = 20

// withdrawProcessingStaleAfter 处理中占位的超时阀值，超过后允许重新接手，
// 避免进程崩溃 / 请求超时留下的悬挂单永久不可审核
const withdrawProcessingStaleAfter = 3 * time.Minute

// withdrawSettleTimeout 资金动作（跨库加币 + 状态推进）的时长上限，
// 避免单据长时间停留在处理中态
const withdrawSettleTimeout = 30 * time.Second

// withdrawCoinFailedRemark 回写到账异常时展示的原因，
// 审核备注会随提现历史返回给业务员端，底层 SQL / 连接错误只能进服务端日志
const withdrawCoinFailedRemark = "平台币发放异常，已转后台处理"

// coinUserTypes 平台币提现允许的目标用户类型：普通用户与主播（剔除 robot）
var coinUserTypes = []int{biz.UserTypeUser, biz.UserTypeAnchor}

// withdrawAuditableStatuses 仍可执行审核动作的状态，用于驳回前的状态校验与条件更新
var withdrawAuditableStatuses = []int8{model.WithdrawStatusPending, model.WithdrawStatusFailed, model.WithdrawStatusProcessing}

// PromotionWithdrawService 业务员提现服务：业务员端申请 / 历史，后台列表与状态审核
//
// 资金口径：
//   - 申请即冻结：提交时同事务扣减业务员余额并写一条负数收益变动日志，驳回时原额退回；
//   - 免审核：申请金额不超过对应方式的免审核额度即直接置为已到账，额度为 0 或未配置一律走人工审核；
//   - 平台币到账需写业务库，跨库无法与主库同事务，故先把单据占位为「处理中」再执行加币（按单号幂等），
//     成功后置为已到账，失败落「到账异常」，后台可重发到账或驳回退回
type PromotionWithdrawService struct {
	service.IService[model.PromotionWithdraw]
	repo        *repoPromotion.PromotionWithdrawRepository
	channelRepo *repoPromotion.PromotionChannelRepository
	// 收款账号、配置等仓储无状态（统一基于全局 db），在构造内自行装配；
	// 收益变动日志与冻结 / 退回同处一个事务，直接以 tx 装配泛型仓储，无需单独字段
	paymentRepo *repoPromotion.PromotionChannelPaymentRepository
	configRepo  *repoCommon.ConfigRepository
	// 业务库仓储：平台币提现的目标用户校验与加币、写资金明细
	userRepo    *repoUser.UserRepository
	userLogRepo *repoUser.UserBusinessLogRepository
	// 业务员服务提供数据权限口径：提现单归属沿业务员的业务部门判定
	channelSvc *PromotionChannelService
}

// NewPromotionWithdrawService 创建业务员提现服务实例
func NewPromotionWithdrawService(
	repo *repoPromotion.PromotionWithdrawRepository,
	channelRepo *repoPromotion.PromotionChannelRepository,
) *PromotionWithdrawService {
	return &PromotionWithdrawService{
		IService:    service.NewService(repo),
		repo:        repo,
		channelRepo: channelRepo,
		paymentRepo: repoPromotion.NewPromotionChannelPaymentRepository(),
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
	AmountRate    float64 // 平台币多送比例（小数，0.35 即多送 35%），仅代理端落单时使用
}

// Rule 业务员端提现须知：规则 + 当前可提现余额 + 已维护的收款账号 + 绑定的平台用户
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

// Apply 业务员端提交提现申请：校验方式与额度、取收款信息快照，
// 在同一事务内冻结扣减余额并落单，命中免审核额度时直接置为已到账（平台币随后执行加币）
func (s *PromotionWithdrawService) Apply(ctx context.Context, channelID uint, req dto.WithdrawApplyRequest) (*dto.WithdrawApplyResponse, error) {
	typ := strings.TrimSpace(req.Type)
	if !isWithdrawType(typ) {
		return nil, errors.New("unsupported withdrawal method")
	}

	amount := roundMoney(req.Amount)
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
	if realAmount <= 0 {
		return nil, errors.New("net amount after fee must be greater than 0")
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

	// 收款信息取申请时的快照：银行卡 / 钱包必须已有后台维护的账号，平台币须是状态正常的普通用户或主播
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
		user, uerr := s.coinTargetUser(ctx, req.UserID)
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
			// 单据与冻结金额已落库，本笔提现已被受理：失败只影响到账状态，照常返回受理成功并带上异常状态，
			// 避免业务员端把「已受理」误读成「申请失败」而重新提交，导致同一笔资金被重复冻结
			log.Printf("提现单 %s 免审核发放平台币失败: %v", row.WithdrawNo, cerr)
			if markErr := s.markFailed(ctx, row.ID, withdrawCoinFailedRemark); markErr != nil {
				log.Printf("提现单 %s 回落到账异常失败: %v", row.WithdrawNo, markErr)
			} else {
				row.Status = model.WithdrawStatusFailed
			}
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

// ListByChannel 业务员端提现历史，业务员 ID 由登录会话恒定限定，按主键倒序分页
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

// SearchCoinUsers 平台币提现的目标用户检索：返回状态正常的普通用户与主播（不限归属业务员），
// 键值同时按用户 ID 与昵称模糊匹配，最多 coinSearchLimit 条
func (s *PromotionWithdrawService) SearchCoinUsers(ctx context.Context, keyword string) ([]dto.WithdrawUserOption, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("please enter user ID or nickname")
	}
	db, err := s.bizDB()
	if err != nil {
		return nil, err
	}

	// 模糊键值与后台用户列表同口径：键值自带 % 时按原样作为模式，否则包裹成全模糊
	likeArg := keyword
	if !strings.Contains(likeArg, "%") {
		likeArg = "%" + likeArg + "%"
	}

	// ID 与昵称用 clause.OrConditions 成组，避免裸 OR 的优先级低于 AND 而脱离状态 / 身份过滤；
	// 整型列需先转文本才能参与 LIKE，复用仓储层的方言处理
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

// AssertWithdrawsVisible 校验提现单是否全部在当前管理员可见的业务员范围内（按单内业务员快照判定），
// 供后台审核等写操作前拦截；与业务员列表口径一致
func (s *PromotionWithdrawService) AssertWithdrawsVisible(ctx context.Context, adminID uint, pks []string) error {
	ids, unrestricted, err := s.channelSvc.visibleChannelIDs(ctx, adminID)
	if err != nil {
		return err
	}
	if unrestricted {
		return nil
	}

	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return errors.New("missing withdrawal ID")
	}
	if len(ids) == 0 {
		return errors.New("no permission to operate this withdrawal")
	}

	count, err := gorm.G[model.PromotionWithdraw](s.repo.DB()).
		Where("id IN ?", pks).
		Where("channel_id IN ?", ids).
		Count(ctx, "id")
	if err != nil {
		return err
	}
	// 数量对不上即为目标行不存在或不在可见范围，统一按无权处理，避免借报错探测他人数据
	if count != int64(len(pks)) {
		return errors.New("withdrawal not found or no permission")
	}
	return nil
}

// Audit 后台审核提现单：approve 通过并执行到账、reject 驳回并退回冻结金额、retry 重发平台币到账
func (s *PromotionWithdrawService) Audit(ctx context.Context, pk string, req dto.WithdrawAuditRequest, adminID uint) error {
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

// settle 执行到账：先在持锁事务内把单据占位为「处理中」，再执行资金动作，
// 使同一单的并发审核在主库行锁上串行化，避免「一人加币、一人退余额」的双重支出
// approve 只从「待审核」进入，retry 只从「到账异常」进入；
// 「处理中」仅在占位超时（进程崩溃 / 请求超时）后才允许接手
func (s *PromotionWithdrawService) settle(ctx context.Context, pk, remark string, adminID uint, retryOnly bool) error {
	var row model.PromotionWithdraw
	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		loaded, lerr := lockWithdraw(ctx, tx, pk)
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
		if _, uerr := gorm.G[model.PromotionWithdraw](tx).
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

	// 资金动作单独限时，避免单据长时间停留在处理中态
	settleCtx, cancel := context.WithTimeout(ctx, withdrawSettleTimeout)
	defer cancel()

	// 平台币先写业务库加币（按单号幂等），失败即回落「到账异常」，不动业务员余额（申请时已冻结）；
	// 银行卡 / 钱包无跨库动作，占位后直接推进状态
	if row.Type == model.WithdrawTypeCoin {
		if cerr := s.creditCoin(settleCtx, &row, adminID); cerr != nil {
			log.Printf("提现单 %s 发放平台币失败: %v", row.WithdrawNo, cerr)
			if markErr := s.markFailed(settleCtx, row.ID, withdrawCoinFailedRemark); markErr != nil {
				log.Printf("提现单 %s 回落到账异常失败: %v", row.WithdrawNo, markErr)
				return errors.New("platform coin grant failed and status fell back to exception, please verify by withdrawal number manually")
			}
			return errors.New("platform coin grant failed, marked as receipt exception, can be resent in admin")
		}
	}

	updated, err := s.markPaid(settleCtx, row.ID, remark, adminID)
	if err != nil {
		return err
	}
	if !updated {
		return errors.New("withdrawal status has changed, please refresh and retry")
	}
	return nil
}

// withdrawAuditable 状态是否仍可执行审核动作，已到账 / 已驳回为终态不再受理
func withdrawAuditable(status int8) bool {
	return slicesContains(withdrawAuditableStatuses, status)
}

// withdrawProcessingStale 处理中的占位是否已超时，仅超时后允许重新接手，
// 避免上一个请求仍在发放途中就被并发接手
func withdrawProcessingStale(updatedAt *time.Time) bool {
	if updatedAt == nil {
		return true
	}
	return time.Since(*updatedAt) > withdrawProcessingStaleAfter
}

// reject 驳回提现单：状态置为已驳回，并在同一事务内把冻结金额退回业务员余额、写一条正向收益变动日志
// 允许从「待审核 / 到账异常 / 已超时的处理中」驳回；平台币一律先校验业务库是否已实际加币，
// 已加币则拒绝驳回（避免既拿到平台币又退回余额），应改用重发到账收敛状态
func (s *PromotionWithdrawService) reject(ctx context.Context, pk, remark string, adminID uint) error {
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, err := lockWithdraw(ctx, tx, pk)
		if err != nil {
			return err
		}
		if !withdrawAuditable(row.Status) {
			return errors.New("this withdrawal has been reviewed and cannot be rejected")
		}
		// 未超时的处理中单据可能另一个请求正是发放途中，此刻核对业务库流水还看不到结果，
		// 必须等占位超时后才能接手驳回，否则仍会落到「退了余额又发了币」的双重支出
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

		res := gorm.G[model.PromotionWithdraw](tx).
			Where("id = ? AND status IN ?", pk, withdrawAuditableStatuses).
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
			return errors.New("withdrawal status has changed, please refresh and retry")
		}

		return refundWithdraw(ctx, tx, row, remark, adminID)
	})
}

// refundWithdraw 驳回退回：业务员余额加回冻结金额并写一条正向收益变动日志
// 与驳回状态更新同处一个事务，行锁业务员以保证日志中的「变更前/变更后」与真实余额一致
func refundWithdraw(ctx context.Context, tx *gorm.DB, row *model.PromotionWithdraw, remark string, adminID uint) error {
	var channel model.PromotionChannel
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&channel, "id = ?", row.ChannelID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("owning promoter not found, cannot refund withdrawal amount")
		}
		return err
	}

	before := channel.Balance
	after := roundMoney(before + row.Amount)

	asgs := []clause.Assigner{
		clause.Assignment{Column: clause.Column{Name: "balance"}, Value: gorm.Expr("COALESCE(balance, 0) + ?", row.Amount)},
	}
	if _, err := gorm.G[model.PromotionChannel](tx).Where("id = ?", channel.ID).Set(asgs...).Update(ctx); err != nil {
		return fmt.Errorf("refund withdrawal amount to promoter %d: %w", channel.ID, err)
	}

	operator := int64(adminID)
	// memo 列为 varchar(255)，而审核原因最长可达 255 字符，拼接前先截断避免整笔驳回因写日志失败而回滚
	memo := fmt.Sprintf("提现驳回退回：%s（%s）", row.WithdrawNo, clampRunes(remark, 180))
	log := model.PromotionBalancelog{
		ChannelID: row.ChannelID,
		Amount:    row.Amount,
		Before:    before,
		After:     after,
		Memo:      &memo,
		AdminID:   &operator,
	}
	if err := gorm.G[model.PromotionBalancelog](tx).Create(ctx, &log); err != nil {
		return fmt.Errorf("write withdrawal refund log: %w", err)
	}
	return nil
}

// freeze 冻结扣减：行锁业务员校验状态与余额，扣减 balance、补齐单据归属快照并落单，
// 同时写一条负数收益变动日志，全部在同一事务内完成；返回扣减后的余额
func (s *PromotionWithdrawService) freeze(ctx context.Context, row *model.PromotionWithdraw, auditFree bool) (float64, error) {
	var balanceAfter float64
	err := s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var channel model.PromotionChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&channel, "id = ?", row.ChannelID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("promoter not found")
			}
			return err
		}
		if !channel.Status {
			return errors.New("promoter is disabled and cannot request withdrawal")
		}
		if channel.Balance < row.Amount {
			return fmt.Errorf("insufficient withdrawable balance, current balance %.2f", channel.Balance)
		}

		balanceAfter = roundMoney(channel.Balance - row.Amount)
		if _, err := gorm.G[model.PromotionChannel](tx).
			Where("id = ?", channel.ID).
			Set(clause.Assignment{Column: clause.Column{Name: "balance"}, Value: balanceAfter}).
			Update(ctx); err != nil {
			return fmt.Errorf("deduct withdrawal balance for promoter %d: %w", channel.ID, err)
		}

		// 归属与业务员名称取扣减时的快照，业务员后续改绑业务部门不影响历史单据的数据权限归属；
		// 名称同样落快照，使后台展示口径与按 ID 过滤的口径不会因业务员改绑 / 改名而分叉
		row.ChannelName = channel.Name
		row.CompanyID = channel.CompanyID
		row.PromoterID = channel.PromoterID
		row.CompanyName, row.PromoterName = promotionOwnerNames(ctx, tx, channel.CompanyID, channel.PromoterID)

		if auditFree {
			auditedAt := time.Now()
			row.AuditedAt = &auditedAt
		}
		if err := gorm.G[model.PromotionWithdraw](tx).Create(ctx, row); err != nil {
			return fmt.Errorf("write withdrawal: %w", err)
		}

		memo := fmt.Sprintf("提现冻结：%s（%s）", row.WithdrawNo, withdrawTypeName(row.Type))
		log := model.PromotionBalancelog{
			ChannelID: row.ChannelID,
			Amount:    -row.Amount,
			Before:    channel.Balance,
			After:     balanceAfter,
			Memo:      &memo,
		}
		if err := gorm.G[model.PromotionBalancelog](tx).Create(ctx, &log); err != nil {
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
func (s *PromotionWithdrawService) markPaid(ctx context.Context, id uint, remark string, adminID uint) (bool, error) {
	asgs := []clause.Assigner{
		clause.Assignment{Column: clause.Column{Name: "status"}, Value: model.WithdrawStatusPaid},
		clause.Assignment{Column: clause.Column{Name: "admin_id"}, Value: adminID},
		clause.Assignment{Column: clause.Column{Name: "audited_at"}, Value: time.Now()},
		clause.Assignment{Column: clause.Column{Name: "updated_at"}, Value: time.Now()},
	}
	if remark != "" {
		asgs = append(asgs, clause.Assignment{Column: clause.Column{Name: "audit_remark"}, Value: clampRunes(remark, 255)})
	}

	affected, err := gorm.G[model.PromotionWithdraw](s.repo.DB().WithContext(ctx)).
		Where("id = ? AND status = ?", id, model.WithdrawStatusProcessing).
		Set(asgs...).
		Update(ctx)
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// markFailed 把单据回落为「到账异常」并记录原因，供后台重发或驳回
// 免审核直发的单建单即为已到账，审核路径的单此时处于处理中，两种来源都要能回落
func (s *PromotionWithdrawService) markFailed(ctx context.Context, id uint, reason string) error {
	_, err := gorm.G[model.PromotionWithdraw](s.repo.DB().WithContext(ctx)).
		Where("id = ? AND status IN ?", id, []int8{model.WithdrawStatusProcessing, model.WithdrawStatusPaid}).
		Set(
			clause.Assignment{Column: clause.Column{Name: "status"}, Value: model.WithdrawStatusFailed},
			clause.Assignment{Column: clause.Column{Name: "audit_remark"}, Value: clampRunes(reason, 255)},
			clause.Assignment{Column: clause.Column{Name: "updated_at"}, Value: time.Now()},
		).Update(ctx)
	if err != nil {
		return fmt.Errorf("fall back withdrawal %d to receipt exception: %w", id, err)
	}
	return nil
}

// creditCoin 平台币提现到账：在业务库给目标用户加币并写资金明细
// 以「备注含提现单号」的明细作为幂等键，重发到账不会二次加币；与主库不同事务
func (s *PromotionWithdrawService) creditCoin(ctx context.Context, row *model.PromotionWithdraw, adminID uint) error {
	db, err := s.bizDB()
	if err != nil {
		return err
	}
	if row.UserID <= 0 {
		return errors.New("withdrawal lacks platform coin recipient user")
	}

	comment := coinLogCommentPrefix + row.WithdrawNo
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先锁目标用户行，使同一用户的并发发放串行化
		var user biz.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			First(&user, "id = ?", row.UserID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("target user not found")
			}
			return err
		}
		if user.Status != biz.UserStatusNormal {
			return errors.New("target user is banned, cannot grant platform coins")
		}

		var business biz.UserBusiness
		found, err := lockBusinessByID(ctx, tx, uint(row.UserID), &business)
		if err != nil {
			return err
		}

		// 幂等校验必须放在取锁之后，并同样用锁定读：本事务的普通一致性读沿用事务开始时的快照，
		// 读不到并发事务刚提交的流水，会造成二次加币；泛型 API 未暴露 Clauses，此处使用传统 API
		var credited int64
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Model(&biz.UserBusinessLog{}).
			Where("user_id = ? AND comment IN ?", uint(row.UserID), coinLogComments(row.WithdrawNo)).
			Count(&credited).Error; err != nil {
			return fmt.Errorf("verify platform coin receipt records: %w", err)
		}
		if credited > 0 {
			return nil
		}

		before := business.Amount
		after := roundMoney(before + row.RealAmount)
		if found {
			if _, err := gorm.G[biz.UserBusiness](tx).Where("id = ?", row.UserID).
				Set(clause.Assignment{Column: clause.Column{Name: "amount"}, Value: after}).
				Update(ctx); err != nil {
				return fmt.Errorf("failed to grant platform coins: %w", err)
			}
		} else {
			// 业务扩展表尚无该用户记录（历史数据缺失），按零余额补建
			business.ID = uint(row.UserID)
			business.Amount = after
			if err := tx.Create(&business).Error; err != nil {
				return fmt.Errorf("failed to grant platform coins: %w", err)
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
			return fmt.Errorf("write platform coin receipt records: %w", err)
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
		Where("user_id = ? AND comment IN ?", uint(row.UserID), coinLogComments(row.WithdrawNo)).
		Count(ctx, "id")
	if err != nil {
		return false, fmt.Errorf("verify platform coin receipt records: %w", err)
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

// channelPayment 取业务员指定方式的收款账号，未维护或信息不完整时返回可读错误
func (s *PromotionWithdrawService) channelPayment(ctx context.Context, channelID uint, typ string) (*model.PromotionChannelPayment, error) {
	payment, err := gorm.G[model.PromotionChannelPayment](s.paymentRepo.DB()).
		Where("channel_id = ? AND type = ?", channelID, typ).
		First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("no %s payment account yet, please contact your channel to add one before requesting withdrawal", paymentTypeName(typ))
		}
		return nil, err
	}

	if typ == model.PaymentTypeBank {
		if strings.TrimSpace(payment.PayeeName) == "" || strings.TrimSpace(payment.Account) == "" || strings.TrimSpace(payment.BankName) == "" {
			return nil, errors.New("bank payment account is incomplete, please complete it before requesting withdrawal")
		}
	} else if strings.TrimSpace(payment.Currency) == "" || strings.TrimSpace(payment.Address) == "" {
		return nil, errors.New("wallet payment account is incomplete, please complete it before requesting withdrawal")
	}
	return &payment, nil
}

// coinTargetUser 校验平台币提现的目标用户：状态正常的普通用户或主播，不限归属业务员
func (s *PromotionWithdrawService) coinTargetUser(ctx context.Context, userID int64) (*biz.User, error) {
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
	if !slicesContains(coinUserTypes, user.Type) {
		return nil, errors.New("withdrawal user identity cannot receive platform coins")
	}
	return &user, nil
}

// bizDB 取业务库实例，未配置时返回错误（避免回落到主库查错表）
func (s *PromotionWithdrawService) bizDB() (*gorm.DB, error) {
	db := database.ExtraDB(repoUser.ExtraDBName)
	if db == nil {
		return nil, fmt.Errorf("business database %s is not configured, cannot process platform coin withdrawal", repoUser.ExtraDBName)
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
	return "", errors.New("failed to generate withdrawal number, please retry")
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

// slicesContains 切片是否包含目标值
func slicesContains[T comparable](list []T, v T) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// clampRunes 按字符数截断文本， varchar 列以字符计数，
// 直接按字节截取会把多字节汉字切坏导致写入报错
func clampRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// promotionOwnerNames 取业务员所属公司与业务部门的名称快照，与提现单同事务读取；
// 记录缺失不阻断申请，名称置空即可（后台仍可按归属 ID 过滤）
func promotionOwnerNames(ctx context.Context, tx *gorm.DB, companyID, promoterID int64) (string, string) {
	companyName := ""
	if companyID > 0 {
		if company, err := gorm.G[model.PromotionCompany](tx).Where("id = ?", companyID).First(ctx); err == nil {
			companyName = company.Name
		}
	}
	promoterName := ""
	if promoterID > 0 {
		if promoter, err := gorm.G[model.PromotionPromoter](tx).Where("id = ?", promoterID).First(ctx); err == nil {
			promoterName = promoter.Name
		}
	}
	return companyName, promoterName
}

// lockWithdraw 以 FOR UPDATE 锁读取提现单，泛型 API 未暴露 Clauses，此处使用传统 API
func lockWithdraw(ctx context.Context, tx *gorm.DB, pk string) (*model.PromotionWithdraw, error) {
	var row model.PromotionWithdraw
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		First(&row, "id = ?", pk).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("withdrawal not found")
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
