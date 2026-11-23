package promotion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/bindx"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoScore "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion/score"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 业务员推广链接前缀存于 configs 表的推广分组，变量名为 prefix_url
const (
	promotionConfigGroup      = "promotion"
	configKeyChannelPrefixURL = "prefix_url"
)

// PromotionChannelService 业务员服务
type PromotionChannelService struct {
	service.IService[model.PromotionChannel]
	repo          *repoPromotion.PromotionChannelRepository
	balanceLogSvc service.IService[model.PromotionBalancelog] // 两类变动记录服务：业务员页需要按业务员展示自身的收益 / 积分变动，仅用于只读查询
	scoreLogSvc   service.IService[model.PromotionScoreLog]
	userRepo      *repoUser.UserRepository     // 业务库用户仓储：删除业务员前用于校验业务员名下是否仍有用户
	configRepo    *repoCommon.ConfigRepository // 配置仓储：读取推广分组的 prefix_url 以拼接业务员推广链接
}

// NewPromotionChannelService 创建业务员服务实例
func NewPromotionChannelService(repo *repoPromotion.PromotionChannelRepository) *PromotionChannelService {
	return &PromotionChannelService{
		IService:      service.NewService(repo),
		repo:          repo,
		balanceLogSvc: service.NewService[model.PromotionBalancelog](repoPromotion.NewPromotionBalancelogRepository()),
		scoreLogSvc:   service.NewService[model.PromotionScoreLog](repoScore.NewPromotionScoreLogRepository()),
		userRepo:      repoUser.NewUserRepository(),
		configRepo:    repoCommon.NewConfigRepository(),
	}
}

// BalanceLogs 指定业务员的收益变动记录
func (s *PromotionChannelService) BalanceLogs(ctx context.Context, pk string, opts service.Options, adminID uint) ([]model.PromotionBalancelog, int64, error) {
	// 所属业务员由路径参数限定，无需预加载业务员本身，只需操作人名称
	opts.Preloads = []repository.Preload{{Association: "Admin"}}
	return channelLogs(ctx, s, pk, adminID, opts, s.balanceLogSvc)
}

// ScoreLogs 指定业务员的积分变动记录
func (s *PromotionChannelService) ScoreLogs(ctx context.Context, pk string, opts service.Options, adminID uint) ([]model.PromotionScoreLog, int64, error) {
	opts.Preloads = []repository.Preload{{Association: "Admin"}}
	return channelLogs(ctx, s, pk, adminID, opts, s.scoreLogSvc)
}

// 变动记录的共用查询流程（T 为以 channel_id 关联业务员的日志模型）：
// 业务员 ID 取自路径参数并先校验其可见性，避免前端伪造条件翻查他人业务员的记录
func channelLogs[T any](ctx context.Context, s *PromotionChannelService, pk string, adminID uint, opts service.Options, svc service.IService[T]) ([]T, int64, error) {
	if strings.TrimSpace(pk) == "" {
		return nil, 0, errors.New("missing promoter ID")
	}
	if err := s.AssertChannelsVisible(ctx, adminID, []string{pk}); err != nil {
		return nil, 0, err
	}

	// 业务员条件恒定置于首位，前端的筛选、排序、分页条件仍走标准 wheres
	opts.Wheres = append([]service.WhereGroup{{
		Wheres: []service.Where{{Field: "channel_id", Operator: "eq", Value: pk}},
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

// ChannelPayments 指定业务员的收款账号列表（银行卡 / 钱包各最多一条），先校验业务员可见再按类型返回
func (s *PromotionChannelService) ChannelPayments(ctx context.Context, pk string, adminID uint) ([]model.PromotionChannelPayment, error) {
	pk = strings.TrimSpace(pk)
	if pk == "" {
		return nil, errors.New("missing promoter ID")
	}
	if err := s.AssertChannelsVisible(ctx, adminID, []string{pk}); err != nil {
		return nil, err
	}
	return gorm.G[model.PromotionChannelPayment](s.repo.DB()).
		Where("channel_id = ?", pk).
		Order("type").
		Find(ctx)
}

// SaveChannelPayments 保存指定业务员的收款账号：bank / wallet 任一为 nil 表示不改动该方式；
// 提交内容全部为空则删除该方式已有记录，否则按 (channel_id, type) 新增或更新（每种方式仅一条，靠唯一索引保证）。
// 两种方式在同一事务内写入，避免部分成功导致状态不一致
func (s *PromotionChannelService) SaveChannelPayments(ctx context.Context, pk string, req dto.ChannelPaymentSaveRequest, adminID uint) error {
	pk = strings.TrimSpace(pk)
	if pk == "" {
		return errors.New("missing promoter ID")
	}
	if err := s.AssertChannelsVisible(ctx, adminID, []string{pk}); err != nil {
		return err
	}
	channelID, err := strconv.ParseInt(pk, 10, 64)
	if err != nil {
		return errors.New("invalid promoter ID format")
	}

	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if req.Bank != nil {
			payee := strings.TrimSpace(req.Bank.PayeeName)
			account := strings.TrimSpace(req.Bank.Account)
			bankName := strings.TrimSpace(req.Bank.BankName)
			if payee == "" && account == "" && bankName == "" {
				if err := deletePayment(ctx, tx, pk, model.PaymentTypeBank); err != nil {
					return err
				}
			} else {
				if payee == "" || account == "" || bankName == "" {
					return errors.New("bank transfer requires payee name, account number and bank name")
				}
				row := &model.PromotionChannelPayment{
					ChannelID: channelID,
					Type:      model.PaymentTypeBank,
					PayeeName: payee,
					Account:   account,
					BankName:  bankName,
				}
				if err := upsertPayment(ctx, tx, row, []string{"payee_name", "account", "bank_name", "updated_at"}); err != nil {
					return err
				}
			}
		}

		if req.Wallet != nil {
			currency := strings.TrimSpace(req.Wallet.Currency)
			address := strings.TrimSpace(req.Wallet.Address)
			if currency == "" && address == "" {
				if err := deletePayment(ctx, tx, pk, model.PaymentTypeWallet); err != nil {
					return err
				}
			} else {
				if currency == "" || address == "" {
					return errors.New("wallet payment requires currency and address")
				}
				row := &model.PromotionChannelPayment{
					ChannelID: channelID,
					Type:      model.PaymentTypeWallet,
					Currency:  currency,
					Address:   address,
				}
				if err := upsertPayment(ctx, tx, row, []string{"currency", "address", "updated_at"}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// upsertPayment 按 (channel_id, type) 幂等写入一条收款记录，冲突时按 updateCols 覆盖更新
// 依赖 (channel_id, type) 唯一索引，MySQL 走 ON DUPLICATE KEY UPDATE，PostgreSQL 走 ON CONFLICT DO UPDATE
func upsertPayment(ctx context.Context, tx *gorm.DB, row *model.PromotionChannelPayment, updateCols []string) error {
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "channel_id"}, {Name: "type"}},
		DoUpdates: clause.AssignmentColumns(updateCols),
	}).Create(row).Error
}

// deletePayment 删除业务员某一种收款方式的已有记录（清空该方式），无记录时静默成功
func deletePayment(ctx context.Context, tx *gorm.DB, channelID, typ string) error {
	_, err := gorm.G[model.PromotionChannelPayment](tx).
		Where("channel_id = ? AND type = ?", channelID, typ).
		Delete(ctx)
	return err
}

// ChannelIdentity 当前登录管理员在推广体系中的绑定身份，供前端把公司 / 业务部门 / 业务员三联筛选
// 默认为自身并隐藏对应字段（新增 / 编辑表单同样据此锁定）；某项为 0 表示该层级不锁定，字段保持自由选择
type ChannelIdentity struct {
	CompanyID   int64  `json:"company_id"`
	PromoterID  int64  `json:"promoter_id"`
	ChannelID   int64  `json:"channel_id"`   // 仅当账号恰好绑定一条业务员记录时返回，绑定多条时无法用单值表达，交回自由选择
	ChannelCode string `json:"channel_code"` // 绑定业务员记录的编码，供以 code 归属的列表（如推广代理）锁定第三级业务员筛选
}

// MyIdentity 解析当前登录管理员绑定的推广公司、业务部门与业务员，口径见 binding（由窄到宽：业务员 → 业务部门 → 公司）
// 超管与未绑定推广体系的账号各项均为 0；查不到绑定记录一律视为未绑定而非错误
func (s *PromotionChannelService) MyIdentity(ctx context.Context, adminID uint) (*ChannelIdentity, error) {
	b, err := s.binding(ctx, adminID)
	if err != nil {
		return nil, err
	}
	return &ChannelIdentity{CompanyID: b.lockCompanyID, PromoterID: b.lockPromoterID, ChannelID: b.lockChannelID, ChannelCode: b.lockChannelCode}, nil
}

// promotionBinding 当前管理员的推广体系绑定身份：可见集合 + 可用于前端锁定的单值绑定
// unrestricted 为 true 表示超管不受限；集合为空切片表示无任何可见数据而非不受限
type promotionBinding struct {
	unrestricted    bool   // 超管不受限，两个集合均无意义
	channelIDs      []uint // 可见业务员主键
	promoterIDs     []uint // 可见业务部门主键
	lockCompanyID   int64  // 锁定为自身的公司 ID，0 表示不锁定
	lockPromoterID  int64  // 锁定为自身的业务部门 ID，0 表示不锁定
	lockChannelID   int64  // 锁定为自身的业务员 ID，0 表示不锁定
	lockChannelCode string // 锁定为自身的业务员编码，空表示不锁定（供以 code 归属的列表锁定业务员）
}

// binding 解析绑定身份与可见集合，命中即止（窄口径优先）：
//   - 绑定业务员（promotion_channel.admin_id）：只可见自身名下的业务员记录，业务部门与公司取其归属
//   - 绑定业务部门（promotion_promoter.admin_id）：沿 pid 树看自身与全部下级业务部门对接的业务员
//   - 绑定公司（promotion_company.admin_id）：看公司名下全部业务部门（整棵树）对接的业务员
//   - 三类绑定都没有：可见集合为空
//
// 单值锁定只在对应层级恰好绑定一条记录时给出，避免多单绑定时把筛选条件锁到其中一条上
func (s *PromotionChannelService) binding(ctx context.Context, adminID uint) (*promotionBinding, error) {
	if super, err := permission.New().IsSuperAdmin(ctx, adminID); err != nil {
		return nil, err
	} else if super {
		return &promotionBinding{unrestricted: true}, nil
	}

	db := s.repo.DB().WithContext(ctx)
	b := &promotionBinding{channelIDs: []uint{}, promoterIDs: []uint{}}

	channels, err := gorm.G[model.PromotionChannel](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query bound promoter: %w", err)
	}
	if len(channels) > 0 {
		b.channelIDs = channelIDsOf(channels)
		b.promoterIDs = promoterIDsOf(channels)
		if len(channels) == 1 {
			b.lockChannelID = int64(channels[0].ID)
			b.lockChannelCode = strings.TrimSpace(util.FromPtr(channels[0].Code))
			b.lockPromoterID = channels[0].PromoterID
			b.lockCompanyID = channels[0].CompanyID
		}
		return b, nil
	}

	promoters, err := gorm.G[model.PromotionPromoter](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query bound channel: %w", err)
	}
	if len(promoters) > 0 {
		if err := s.setPromoterScope(ctx, db, b, promoterRootIDs(promoters)); err != nil {
			return nil, err
		}
		if len(promoters) == 1 {
			b.lockPromoterID = int64(promoters[0].ID)
			b.lockCompanyID = promoters[0].CompanyID
		}
		return b, nil
	}

	companies, err := gorm.G[model.PromotionCompany](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query bound company: %w", err)
	}
	if len(companies) == 0 {
		return b, nil
	}
	if len(companies) == 1 {
		b.lockCompanyID = int64(companies[0].ID)
	}
	companyIDs := make([]int64, 0, len(companies))
	for _, c := range companies {
		companyIDs = append(companyIDs, int64(c.ID))
	}
	owned, err := gorm.G[model.PromotionPromoter](db).Where("company_id IN ?", companyIDs).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query channels of company: %w", err)
	}
	if err := s.setPromoterScope(ctx, db, b, promoterRootIDs(owned)); err != nil {
		return nil, err
	}
	return b, nil
}

// setPromoterScope 以给定的业务部门集合为根，沿 pid 树展开为「自身与全部下级」，
// 并据此收集这些业务部门对接的业务员集合（公司账号名下的部门已是整棵树，展开对下级无副作用）
func (s *PromotionChannelService) setPromoterScope(ctx context.Context, db *gorm.DB, b *promotionBinding, roots []int64) error {
	if len(roots) == 0 {
		return nil
	}
	all, err := gorm.G[model.PromotionPromoter](db).Find(ctx)
	if err != nil {
		return fmt.Errorf("query channel tree: %w", err)
	}
	b.promoterIDs = descendantIDs(all, roots)

	channels, err := gorm.G[model.PromotionChannel](db).Where("promoter_id IN ?", b.promoterIDs).Find(ctx)
	if err != nil {
		return fmt.Errorf("query visible promoters: %w", err)
	}
	b.channelIDs = channelIDsOf(channels)
	return nil
}

// promoterRootIDs 提取业务部门记录的主键作为子树展开的根
func promoterRootIDs(promoters []model.PromotionPromoter) []int64 {
	roots := make([]int64, 0, len(promoters))
	for _, p := range promoters {
		roots = append(roots, int64(p.ID))
	}
	return roots
}

// channelIDsOf 提取业务员记录的主键集合
func channelIDsOf(channels []model.PromotionChannel) []uint {
	ids := make([]uint, 0, len(channels))
	for _, ch := range channels {
		ids = append(ids, ch.ID)
	}
	return ids
}

// promoterIDsOf 提取业务员记录上所属业务部门的主键集合（去重，跳过未归属的 0 值）
func promoterIDsOf(channels []model.PromotionChannel) []uint {
	seen := make(map[int64]struct{}, len(channels))
	ids := make([]uint, 0, len(channels))
	for _, ch := range channels {
		if ch.PromoterID <= 0 {
			continue
		}
		if _, ok := seen[ch.PromoterID]; ok {
			continue
		}
		seen[ch.PromoterID] = struct{}{}
		ids = append(ids, uint(ch.PromoterID))
	}
	return ids
}

// VisiblePromoterIDs 业务部门数据权限的可见集合，供控制器以 promoter_id / id IN 过滤：
// 超管返回 nil 表示不受限；绑定业务员时返回其所属业务部门；绑定业务部门时返回自身沿 pid 树的全部下级；
// 仅绑定公司时返回该公司名下全部业务部门；其余账号返回空切片，表示无任何可见数据而非不受限
func (s *PromotionChannelService) VisiblePromoterIDs(ctx context.Context, adminID uint) ([]uint, error) {
	ids, unrestricted, err := s.visiblePromoterIDs(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if unrestricted {
		return nil, nil
	}
	return ids, nil
}

// VisibleChannelIDs 业务员数据权限的可见业务员主键集合，口径见 binding：
// 超管返回 nil 表示不受限；绑定业务员的账号只返回自身名下的业务员（不再包含同部门的其他业务员）；
// 其余账号返回其可见业务部门对接的全部业务员；未绑定推广体系返回空切片，表示无任何可见数据而非不受限
func (s *PromotionChannelService) VisibleChannelIDs(ctx context.Context, adminID uint) ([]uint, error) {
	ids, unrestricted, err := s.visibleChannelIDs(ctx, adminID)
	if err != nil || unrestricted {
		return nil, err
	}
	return ids, nil
}

// visibleChannelIDs 当前管理员可见的业务员主键集合与是否不受限，是 binding 的取值快捷方式
func (s *PromotionChannelService) visibleChannelIDs(ctx context.Context, adminID uint) (ids []uint, unrestricted bool, err error) {
	b, err := s.binding(ctx, adminID)
	if err != nil {
		return nil, false, err
	}
	return b.channelIDs, b.unrestricted, nil
}

// VisibleChannelCodes 可见业务员编码集合，供以「编码」作为归属键的表过滤（promotion_agent.code 存的就是所属业务员编码，
// 与用户列表跨库过滤用的 channel_code 同源）。
// 超管返回 nil 表示不受限；业务员编码唯一索引保证集合之间不会串号
func (s *PromotionChannelService) VisibleChannelCodes(ctx context.Context, adminID uint) ([]string, error) {
	ids, err := s.VisibleChannelIDs(ctx, adminID)
	if err != nil || ids == nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []string{}, nil
	}

	channels, err := gorm.G[model.PromotionChannel](s.repo.DB().WithContext(ctx)).
		Select("code").
		Where("id IN ?", ids).
		Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query visible promoter codes: %w", err)
	}
	return channelCodesOf(channels), nil
}

// channelCodesOf 提取业务员记录的编码集合（跳过空编码，编码本身唯一无需去重）
func channelCodesOf(channels []model.PromotionChannel) []string {
	codes := make([]string, 0, len(channels))
	for _, ch := range channels {
		code := strings.TrimSpace(util.FromPtr(ch.Code))
		if code == "" {
			continue
		}
		codes = append(codes, code)
	}
	return codes
}

// AssertChannelsVisible 校验目标业务员是否全部在当前管理员的数据权限范围内，供更新 / 删除 / 排序等写操作使用
// 基类的写操作只按主键定位记录，不会附带读路径的过滤条件，故必须在执行前显式拦截
func (s *PromotionChannelService) AssertChannelsVisible(ctx context.Context, adminID uint, pks []string) error {
	b, err := s.binding(ctx, adminID)
	if err != nil {
		return err
	}
	if b.unrestricted {
		return nil
	}

	visible := make(map[uint]struct{}, len(b.channelIDs))
	for _, id := range b.channelIDs {
		visible[id] = struct{}{}
	}
	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return errors.New("missing promoter ID")
	}
	for _, pk := range pks {
		id, cerr := strconv.ParseUint(pk, 10, 64)
		_, ok := visible[uint(id)]
		// 解析失败、集合为空或目标不在可见范围，统一按无权处理，避免借报错探测他人数据是否存在
		if cerr != nil || !ok {
			return errors.New("promoter not found or no permission")
		}
	}
	return nil
}

// visiblePromoterIDs 当前管理员可见的业务部门集合与是否不受限，是 binding 的取值快捷方式
func (s *PromotionChannelService) visiblePromoterIDs(ctx context.Context, adminID uint) (ids []uint, unrestricted bool, err error) {
	b, err := s.binding(ctx, adminID)
	if err != nil {
		return nil, false, err
	}
	return b.promoterIDs, b.unrestricted, nil
}

// VisibleCompanyIDs 公司数据权限的可见推广公司 ID 集合，供控制器以 id IN 过滤（口径对齐业务员列表）:
// 超管返回 nil 表示不受限；公司账号返回其绑定的公司（即使名下暂无业务部门也可见本公司）；
// 业务部门 / 业务员账号返回可见业务部门所属的公司（去重）；
// 两类绑定都没有的账号返回空切片，表示无任何可见数据而非不受限
func (s *PromotionChannelService) VisibleCompanyIDs(ctx context.Context, adminID uint) ([]uint, error) {
	b, err := s.binding(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if b.unrestricted {
		return nil, nil
	}

	db := s.repo.DB().WithContext(ctx)
	ids := make([]uint, 0)
	seen := make(map[uint]struct{})
	add := func(id uint) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	// 直接绑定的公司：与是否名下有业务部门无关，保证公司账号始终可见自身公司
	companies, err := gorm.G[model.PromotionCompany](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range companies {
		add(c.ID)
	}

	// 沿业务部门身份推导的公司：复用 binding 的可见业务部门集合（业务员账号已收窄到自身归属）
	if len(b.promoterIDs) > 0 {
		promoters, err := gorm.G[model.PromotionPromoter](db).Where("id IN ?", b.promoterIDs).Find(ctx)
		if err != nil {
			return nil, err
		}
		for _, p := range promoters {
			if p.CompanyID > 0 {
				add(uint(p.CompanyID))
			}
		}
	}
	return ids, nil
}

// descendantIDs 自给定的根节点向下收集自身与全部下级业务部门 ID（沿 promotion_promoter.pid）
// pid 指向自身或形成环路的节点会被跳过，避免异常数据导致死循环
func descendantIDs(all []model.PromotionPromoter, roots []int64) []uint {
	childrenByPid := make(map[int64][]int64, len(all))
	for _, p := range all {
		childrenByPid[p.PID] = append(childrenByPid[p.PID], int64(p.ID))
	}

	seen := make(map[int64]struct{}, len(all))
	queue := append([]int64{}, roots...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		queue = append(queue, childrenByPid[id]...)
	}

	ids := make([]uint, 0, len(seen))
	for id := range seen {
		ids = append(ids, uint(id))
	}
	return ids
}

// AssertChannelLinkedVisible 校验目标记录（T 为以 channel_id 关联业务员的模型，如收益 / 积分变动日志）
// 是否全部落在当前管理员可见的业务员范围内，供各控制器写操作前拦截使用。
// 记录自身不存归属字段，只能经由所属业务员判定，口径与业务员列表完全一致
func AssertChannelLinkedVisible[T any](s *PromotionChannelService, ctx context.Context, adminID uint, pks []string) error {
	channelIDs, err := s.VisibleChannelIDs(ctx, adminID)
	if err != nil {
		return err
	}
	if channelIDs == nil {
		return nil
	}

	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return errors.New("missing record ID")
	}
	if len(channelIDs) == 0 {
		return errors.New("no permission to operate this record")
	}

	count, err := gorm.G[T](s.repo.DB()).
		Where("id IN ?", pks).
		Where("channel_id IN ?", channelIDs).
		Count(ctx, "id")
	if err != nil {
		return err
	}
	// 数量对不上即为目标行不存在或不在可见范围，两种情形统一按无权处理，避免借报错探测他人数据是否存在
	if count != int64(len(pks)) {
		return errors.New("record not found or no permission")
	}
	return nil
}

// uniqPrimaryKey 去除空白主键与重复项，保持原有顺序
func uniqPrimaryKey(pks []string) []string {
	seen := make(map[string]struct{}, len(pks))
	out := make([]string, 0, len(pks))
	for _, pk := range pks {
		pk = strings.TrimSpace(pk)
		if pk == "" {
			continue
		}
		if _, ok := seen[pk]; ok {
			continue
		}
		seen[pk] = struct{}{}
		out = append(out, pk)
	}
	return out
}

// channelAdminGroupID 新增业务员时自动创建的后台登录账号所属角色组 ID（业务员组）
const channelAdminGroupID = uint(5)

// Create 覆写通用创建方法: 业务员编码在落库后按 sqids 方案以主键 id 生成（天然唯一，无需提交与判重）；
// 等级未提交时默认 1 级；
// 并在同一事务内以前端输入的登录账号名创建 admin 账号（昵称取业务员名称，角色组为业务员），回填 admin_id
func (s *PromotionChannelService) Create(ctx context.Context, tri *bindx.Tri[model.PromotionChannel], opts service.Options) error {
	// 编码不取提交值，统一在主键生成后由服务端编码回填
	tri.Model.Code = nil

	// 新增表单不携带等级，未提交时默认置 1 级（后续由充值结算、设置经验按门槛重算）
	if tri.Model.Level == nil {
		level := 1
		tri.Model.Level = &level
	}

	m := &tri.Model
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 与推广公司一致：先在同一事务内创建 admin 登录账号并回填 admin_id，保证账号与业务员记录原子创建
		adminID, err := createAdminAccount(ctx, tx, m.AdminUsername, m.Name, m.AdminPassword, channelAdminGroupID)
		if err != nil {
			return err
		}
		m.AdminID = int64(adminID)
		m.AdminUsername = ""
		m.AdminPassword = ""

		var q gorm.CreateInterface[model.PromotionChannel] = gorm.G[model.PromotionChannel](tx)
		if len(opts.SelectFields) > 0 {
			q = q.Select(opts.SelectFields[0], opts.SelectFields[1:])
		}
		if len(opts.OmitFields) > 0 {
			q = q.Omit(opts.OmitFields...)
		}
		if err := q.Create(ctx, m); err != nil {
			return err
		}

		// 主键生成后按 sqids 方案编码业务员编码并在同一事务内回填
		code, err := encodeChannelCode(m.ID)
		if err != nil {
			return err
		}
		m.Code = &code
		return tx.Model(m).UpdateColumn("code", code).Error
	})
}

// Update 覆写通用更新方法: 业务员编码不允许修改（丢弃提交的 code）；登录邮箱与密码列已废弃删除，丢弃提交值避免旧客户端携对应字段更新不存在的列；
// 同时剔除 transient 后台登录账号字段，改名时同步更新绑定 admin 账号的昵称，密码非空时同步修改绑定 admin 账号的密码（与推广公司一致）
func (s *PromotionChannelService) Update(ctx context.Context, tri *bindx.Tri[model.PromotionChannel], opts service.Options) error {
	// 编码在新增时生成后固定不变，编辑时无论提交什么都直接丢弃，维持库内原值
	delete(tri.Map, "code")
	// 登录密码与登录邮箱列已从库中删除，丢弃历史客户端可能提交的值，不再参与更新
	delete(tri.Map, "password")
	delete(tri.Map, "username")

	// 后台登录账号名与密码为 transient 字段不入库，需在更新前剔除；密码与名称用于改后同步绑定 admin 账号
	adminPassword, _ := tri.Map["admin_password"].(string)
	name, _ := tri.Map["name"].(string)
	delete(tri.Map, "admin_password")
	delete(tri.Map, "admin_username")

	if err := s.IService.Update(ctx, tri, opts); err != nil {
		return err
	}

	// 昵称与密码均只在有变更时同步，两者皆未变更则无需定位绑定账号
	if name == "" && adminPassword == "" {
		return nil
	}
	rec, err := gorm.G[model.PromotionChannel](s.repo.DB()).Where("id = ?", opts.PrimaryKeyValue).First(ctx)
	if err != nil {
		return err
	}
	if err := setAdminNickname(ctx, s.repo.DB(), uint(rec.AdminID), name); err != nil {
		return err
	}
	return setAdminPassword(ctx, s.repo.DB(), uint(rec.AdminID), adminPassword)
}

// Delete 覆写通用删除: 业务员名下仍存有正常状态用户时拒绝删除；
// 无法确认口径（业务库未连接 / 查询失败）同样拒绝，避免误删仍有用户的业务员；
// 删除时在同一事务内一并删除业务员关联的 admin 登录账号（与推广公司一致）
func (s *PromotionChannelService) Delete(ctx context.Context, opts service.Options) error {
	occupied, err := s.occupiedChannels(ctx, opts.PrimaryKeyValues)
	if err != nil {
		return err
	}
	if len(occupied) > 0 {
		return fmt.Errorf("promoter %s still has users and cannot be deleted", strings.Join(occupied, "、"))
	}
	if len(opts.PrimaryKeyValues) == 0 {
		return errors.New("please select records to delete")
	}
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先查出待删业务员绑定的 admin_id，供删记录后同步删除账号
		var adminIDs []int64
		if err := tx.Model(new(model.PromotionChannel)).Where("id IN ?", opts.PrimaryKeyValues).Pluck("admin_id", &adminIDs).Error; err != nil {
			return err
		}
		if _, err := gorm.G[model.PromotionChannel](tx).Where("id IN ?", opts.PrimaryKeyValues).Delete(ctx); err != nil {
			return err
		}
		return deleteAdminAccounts(ctx, tx, adminIDs)
	})
}

// occupiedChannels 返回目标业务员中仍存有正常状态用户的描述列表（形如「业务员名(编码) 有 N 个用户」），
// 无占用时返回空列表；编码为空的业务员在业务库不会有对应用户，直接跳过校验
func (s *PromotionChannelService) occupiedChannels(ctx context.Context, pks []string) ([]string, error) {
	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return nil, nil
	}

	channels, err := gorm.G[model.PromotionChannel](s.repo.DB()).
		Select("id", "code", "name").
		Where("id IN ?", pks).
		Find(ctx)
	if err != nil || len(channels) == 0 {
		return nil, err
	}

	byCode := make(map[string]model.PromotionChannel, len(channels))
	codes := make([]string, 0, len(channels))
	for _, ch := range channels {
		code := strings.TrimSpace(util.FromPtr(ch.Code))
		if code == "" {
			continue
		}
		byCode[code] = ch
		codes = append(codes, code)
	}
	if len(codes) == 0 {
		return nil, nil
	}

	// 仓储实例的业务库未配置时会回落至主库，此处先拦截，避免把用户表查错库
	if database.ExtraDB(repoUser.ExtraDBName) == nil {
		return nil, fmt.Errorf("business database %s is not configured, cannot verify promoter users, deletion aborted", repoUser.ExtraDBName)
	}

	counts, err := s.userRepo.CountNormalUsersByCodes(ctx, codes)
	if err != nil {
		return nil, fmt.Errorf("verify promoter users failed: %w", err)
	}

	occupied := make([]string, 0, len(counts))
	for code, cnt := range counts {
		if cnt <= 0 {
			continue
		}
		ch := byCode[code]
		occupied = append(occupied, fmt.Sprintf("%s(%s) 有 %d 个用户", ch.Name, code, cnt))
	}
	// 报错文案排序后输出，避免 map 遍历顺序随机导致同一操作两次提示文案不一致
	sort.Strings(occupied)
	return occupied, nil
}

// ChannelLinkPrefix 读取业务员推广链接前缀（推广分组的 prefix_url 配置），未配置时返回空串
func (s *PromotionChannelService) ChannelLinkPrefix(ctx context.Context) (string, error) {
	cfg, err := s.configRepo.GetConfigsByGroup(ctx, promotionConfigGroup)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(cfg[configKeyChannelPrefixURL]), nil
}

// SetScore 按所选等级设置业务员经验: 以该等级的充值门槛覆盖业务员积分，并按等级表门槛重算业务员等级，
// 同时把本次变更写入积分变动日志表。整体在一个事务内完成，并对业务员行加锁，
// 避免并发调整导致日志中的「变更前/变更后」与实际行数据错位
func (s *PromotionChannelService) SetScore(ctx context.Context, pk string, levelID uint, memo string, adminID uint) error {
	memo = strings.TrimSpace(memo)
	if pk == "" {
		return errors.New("missing promoter ID")
	}
	if memo == "" {
		return errors.New("please fill in the adjustment reason")
	}

	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 行锁读取待调整的业务员（泛型 API 未暴露 Clauses，此处使用传统 API）
		var channel model.PromotionChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&channel, "id = ?", pk).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("promoter not found")
			}
			return err
		}

		// 数据权限: 仅能调整可见范围内的业务员，锁行后再判避免与并发改派错位
		ids, unrestricted, err := s.visibleChannelIDs(ctx, adminID)
		if err != nil {
			return err
		}
		if !unrestricted && !slices.Contains(ids, channel.ID) {
			return errors.New("promoter not found or no permission")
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
		if channel.Score != nil {
			before = *channel.Score
		}

		// 等级重算: 取启用等级中门槛不超过变更后经验的最大等级，无任何匹配则归 0
		var newLevel int64
		reached, err := gorm.G[model.PromotionLevel](tx).
			Where("status = ? AND score <= ?", true, after).
			Order("score DESC, level DESC").
			First(ctx)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			newLevel = reached.Level
		}

		if err := tx.Model(new(model.PromotionChannel)).Where("id = ?", channel.ID).
			Updates(map[string]any{"score": after, "level": newLevel}).Error; err != nil {
			return err
		}

		operator := int64(adminID)
		scoreLog := model.PromotionScoreLog{
			ChannelID: int64(channel.ID),
			Score:     after - before,
			Before:    before,
			After:     after,
			Memo:      &memo,
			AdminID:   &operator,
		}
		return gorm.G[model.PromotionScoreLog](tx).Create(ctx, &scoreLog)
	})
}
