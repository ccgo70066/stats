package promotion

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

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
	"github.com/ai-go-hub/ai-go-admin/pkg/random"
	"github.com/ai-go-hub/ai-go-admin/pkg/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 渠道推广链接前缀存于 configs 表的推广分组，变量名为 prefix_url
const (
	promotionConfigGroup      = "promotion"
	configKeyChannelPrefixURL = "prefix_url"
)

// PromotionChannelService 推广渠道服务
type PromotionChannelService struct {
	service.IService[model.PromotionChannel]
	repo *repoPromotion.PromotionChannelRepository
	// 两类变动记录服务：渠道页需要按渠道展示自身的收益 / 积分变动，仅用于只读查询
	balanceLogSvc service.IService[model.PromotionBalancelog]
	scoreLogSvc   service.IService[model.PromotionScoreLog]
	// 业务库用户仓储：删除渠道前用于校验渠道名下是否仍有用户
	userRepo *repoUser.UserRepository
	// 配置仓储：读取推广分组的 prefix_url 以拼接渠道推广链接
	configRepo *repoCommon.ConfigRepository
}

// NewPromotionChannelService 创建推广渠道服务实例
func NewPromotionChannelService(repo *repoPromotion.PromotionChannelRepository) *PromotionChannelService {
	return &PromotionChannelService{
		IService: service.NewService(repo),
		repo:     repo,
		// 变动记录仓储无状态（统一基于全局 db），在构造内自行装配，避免调用点为只读查询多份依赖
		balanceLogSvc: service.NewService[model.PromotionBalancelog](repoPromotion.NewPromotionBalancelogRepository()),
		scoreLogSvc:   service.NewService[model.PromotionScoreLog](repoScore.NewPromotionScoreLogRepository()),
		userRepo:      repoUser.NewUserRepository(),
		configRepo:    repoCommon.NewConfigRepository(),
	}
}

// BalanceLogs 指定渠道的收益变动记录
func (s *PromotionChannelService) BalanceLogs(ctx context.Context, pk string, opts service.Options, adminID uint) ([]model.PromotionBalancelog, int64, error) {
	// 所属渠道由路径参数限定，无需预加载渠道本身，只需操作人名称
	opts.Preloads = []repository.Preload{{Association: "Admin"}}
	return channelLogs(ctx, s, pk, adminID, opts, s.balanceLogSvc)
}

// ScoreLogs 指定渠道的积分变动记录
func (s *PromotionChannelService) ScoreLogs(ctx context.Context, pk string, opts service.Options, adminID uint) ([]model.PromotionScoreLog, int64, error) {
	opts.Preloads = []repository.Preload{{Association: "Admin"}}
	return channelLogs(ctx, s, pk, adminID, opts, s.scoreLogSvc)
}

// channelLogs 变动记录的共用查询流程（T 为以 channel_id 关联渠道的日志模型）：
// 渠道 ID 取自路径参数并先校验其可见性，避免前端伪造条件翻查他人渠道的记录
func channelLogs[T any](ctx context.Context, s *PromotionChannelService, pk string, adminID uint, opts service.Options, svc service.IService[T]) ([]T, int64, error) {
	if strings.TrimSpace(pk) == "" {
		return nil, 0, errors.New("缺少渠道 ID")
	}
	if err := s.AssertChannelsVisible(ctx, adminID, []string{pk}); err != nil {
		return nil, 0, err
	}

	// 渠道条件恒定置于首位，前端的筛选、排序、分页条件仍走标准 wheres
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

// ChannelPayments 指定渠道的收款账号列表（银行卡 / 钱包各最多一条），先校验渠道可见再按类型返回
func (s *PromotionChannelService) ChannelPayments(ctx context.Context, pk string, adminID uint) ([]model.PromotionChannelPayment, error) {
	pk = strings.TrimSpace(pk)
	if pk == "" {
		return nil, errors.New("缺少渠道 ID")
	}
	if err := s.AssertChannelsVisible(ctx, adminID, []string{pk}); err != nil {
		return nil, err
	}
	return gorm.G[model.PromotionChannelPayment](s.repo.DB()).
		Where("channel_id = ?", pk).
		Order("type").
		Find(ctx)
}

// SaveChannelPayments 保存指定渠道的收款账号：bank / wallet 任一为 nil 表示不改动该方式；
// 提交内容全部为空则删除该方式已有记录，否则按 (channel_id, type) 新增或更新（每种方式仅一条，靠唯一索引保证）。
// 两种方式在同一事务内写入，避免部分成功导致状态不一致
func (s *PromotionChannelService) SaveChannelPayments(ctx context.Context, pk string, req dto.ChannelPaymentSaveRequest, adminID uint) error {
	pk = strings.TrimSpace(pk)
	if pk == "" {
		return errors.New("缺少渠道 ID")
	}
	if err := s.AssertChannelsVisible(ctx, adminID, []string{pk}); err != nil {
		return err
	}
	channelID, err := strconv.ParseInt(pk, 10, 64)
	if err != nil {
		return errors.New("渠道 ID 格式错误")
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
					return errors.New("银行卡收款需完整填写收款人姓名、收款账号、收款银行名称")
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
					return errors.New("钱包收款需完整填写币种与交易地址")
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

// deletePayment 删除渠道某一种收款方式的已有记录（清空该方式），无记录时静默成功
func deletePayment(ctx context.Context, tx *gorm.DB, channelID, typ string) error {
	_, err := gorm.G[model.PromotionChannelPayment](tx).
		Where("channel_id = ? AND type = ?", channelID, typ).
		Delete(ctx)
	return err
}

// ChannelIdentity 当前登录管理员在渠道模块的绑定身份，供前端新增/编辑渠道时
// 隐藏并自动携带对应字段；两项均为 0 表示该账号未绑定推广体系，字段保持自由选择
type ChannelIdentity struct {
	CompanyID  int64 `json:"company_id"`
	PromoterID int64 `json:"promoter_id"`
}

// MyIdentity 解析当前登录管理员绑定的推广公司与业务员:
// 超管不受绑定限制；绑定业务员账号时，业务员为自身、公司取该业务员所属公司；
// 仅绑定公司时只锁定公司。查不到绑定记录（ErrRecordNotFound）视为未绑定而非错误
func (s *PromotionChannelService) MyIdentity(ctx context.Context, adminID uint) (*ChannelIdentity, error) {
	if super, err := permission.New().IsSuperAdmin(ctx, adminID); err != nil {
		return nil, err
	} else if super {
		return new(ChannelIdentity), nil
	}

	promoter, err := gorm.G[model.PromotionPromoter](s.repo.DB()).Where("admin_id = ?", adminID).First(ctx)
	if err == nil {
		return &ChannelIdentity{CompanyID: promoter.CompanyID, PromoterID: int64(promoter.ID)}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	company, err := gorm.G[model.PromotionCompany](s.repo.DB()).Where("admin_id = ?", adminID).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return new(ChannelIdentity), nil
		}
		return nil, err
	}
	return &ChannelIdentity{CompanyID: int64(company.ID)}, nil
}

// VisiblePromoterIDs 渠道数据权限的可见业务员范围，供控制器以 promoter_id IN 过滤（口径对齐用户列表）:
// 超管返回 nil 表示不受限、可见全部渠道；绑定业务员时返回其沿 pid 树的自身与全部下级（部门 → 业务员）；
// 仅绑定公司时返回该公司名下全部业务员（即公司业务员对接的所有渠道）；其余账号返回空切片，表示无任何可见数据而非不受限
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

// AssertChannelsVisible 校验目标渠道是否全部在当前管理员的数据权限范围内，供更新 / 删除 / 排序等写操作使用
// 基类的写操作只按主键定位记录，不会附带读路径的过滤条件，故必须在执行前显式拦截
func (s *PromotionChannelService) AssertChannelsVisible(ctx context.Context, adminID uint, pks []string) error {
	ids, unrestricted, err := s.visiblePromoterIDs(ctx, adminID)
	if err != nil {
		return err
	}
	if unrestricted {
		return nil
	}

	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return errors.New("缺少渠道 ID")
	}
	if len(ids) == 0 {
		return errors.New("无权操作渠道")
	}

	count, err := gorm.G[model.PromotionChannel](s.repo.DB()).
		Where("id IN ?", pks).Where("promoter_id IN ?", ids).Count(ctx, "id")
	if err != nil {
		return err
	}
	// 数量对不上即为目标行不存在或不在可见范围，两种情形统一按无权处理，避免借报错探测他人数据是否存在
	if count != int64(len(pks)) {
		return errors.New("渠道不存在或无权操作")
	}
	return nil
}

// visiblePromoterIDs 解析当前管理员可见的业务员 ID 集合，unrestricted 为 true 时表示不受限
func (s *PromotionChannelService) visiblePromoterIDs(ctx context.Context, adminID uint) (ids []uint, unrestricted bool, err error) {
	if super, err := permission.New().IsSuperAdmin(ctx, adminID); err != nil {
		return nil, false, err
	} else if super {
		return nil, true, nil
	}

	db := s.repo.DB().WithContext(ctx)
	own, err := gorm.G[model.PromotionPromoter](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	if len(own) == 0 {
		// 未绑定业务员的账号：绑定公司时开放公司名下全部业务员对接的渠道，其余不开放渠道数据
		return s.companyPromoterIDs(ctx, db, adminID)
	}

	all, err := gorm.G[model.PromotionPromoter](db).Find(ctx)
	if err != nil {
		return nil, false, err
	}

	roots := make([]int64, 0, len(own))
	for _, p := range own {
		roots = append(roots, int64(p.ID))
	}
	return descendantIDs(all, roots), false, nil
}

// companyPromoterIDs 公司账号的数据权限口径：取当前管理员绑定的公司（promotion_company.admin_id），
// 返回这些公司名下全部业务员 ID（渠道按 promoter_id IN 过滤，即公司业务员对接的全部渠道）；
// 未绑定公司的账号返回空切片，表示无任何可见数据而非不受限
func (s *PromotionChannelService) companyPromoterIDs(ctx context.Context, db *gorm.DB, adminID uint) (ids []uint, unrestricted bool, err error) {
	companies, err := gorm.G[model.PromotionCompany](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	if len(companies) == 0 {
		return []uint{}, false, nil
	}

	companyIDs := make([]int64, 0, len(companies))
	for _, c := range companies {
		companyIDs = append(companyIDs, int64(c.ID))
	}
	promoters, err := gorm.G[model.PromotionPromoter](db).Where("company_id IN ?", companyIDs).Find(ctx)
	if err != nil {
		return nil, false, err
	}

	ids = make([]uint, 0, len(promoters))
	for _, p := range promoters {
		ids = append(ids, p.ID)
	}
	return ids, false, nil
}

// VisibleCompanyIDs 公司数据权限的可见推广公司 ID 集合，供控制器以 id IN 过滤（口径对齐渠道列表）:
// 超管返回 nil 表示不受限；公司账号返回其绑定的公司（即使名下暂无业务员也可见本公司）；
// 业务员账号返回可见业务员（自身沿 pid 树的自身与下级）所属的公司（去重）；
// 两类绑定都没有的账号返回空切片，表示无任何可见数据而非不受限
func (s *PromotionChannelService) VisibleCompanyIDs(ctx context.Context, adminID uint) ([]uint, error) {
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

	// 直接绑定的公司：与是否名下有业务员无关，保证公司账号始终可见自身公司
	companies, err := gorm.G[model.PromotionCompany](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range companies {
		add(c.ID)
	}

	// 沿业务员身份推导的公司：复用渠道口径的可见业务员集合（超管在此直接短路）
	promoterIDs, unrestricted, err := s.visiblePromoterIDs(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if unrestricted {
		return nil, nil
	}
	if len(promoterIDs) > 0 {
		promoters, err := gorm.G[model.PromotionPromoter](db).Where("id IN ?", promoterIDs).Find(ctx)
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

// descendantIDs 自给定的根节点向下收集自身与全部下级业务员 ID（沿 promotion_promoter.pid）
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

// AssertChannelLinkedVisible 校验目标记录（T 为以 channel_id 关联渠道的模型，如收益 / 积分变动日志）
// 是否全部落在当前管理员可见的渠道范围内，供各控制器写操作前拦截使用。
// 记录自身不存归属字段，只能经由所属渠道判定，口径与渠道列表完全一致
func AssertChannelLinkedVisible[T any](s *PromotionChannelService, ctx context.Context, adminID uint, pks []string) error {
	ids, unrestricted, err := s.visiblePromoterIDs(ctx, adminID)
	if err != nil {
		return err
	}
	if unrestricted {
		return nil
	}

	pks = uniqPrimaryKey(pks)
	if len(pks) == 0 {
		return errors.New("缺少记录 ID")
	}
	if len(ids) == 0 {
		return errors.New("无权操作该记录")
	}

	// 先取回可见渠道 ID 再比对，避免在泛型查询里拼接子查询
	visibleChannels, err := gorm.G[model.PromotionChannel](s.repo.DB()).
		Select("id").
		Where("promoter_id IN ?", ids).
		Find(ctx)
	if err != nil {
		return err
	}
	channelIDs := make([]uint, 0, len(visibleChannels))
	for _, ch := range visibleChannels {
		channelIDs = append(channelIDs, ch.ID)
	}
	if len(channelIDs) == 0 {
		return errors.New("无权操作该记录")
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
		return errors.New("记录不存在或无权操作")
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

// channelCodeLength 渠道编码长度：6 位大写字母 + 数字
const channelCodeLength = 6

// channelAdminGroupID 新增推广渠道时自动创建的后台登录账号所属角色组 ID（推广渠道组）
const channelAdminGroupID = uint(5)

// Create 覆写通用创建方法: 渠道编码留空时自动生成并判重、指定时判重；登录邮箱校验格式并判重；等级未提交时默认 1 级；
// 并在同一事务内以前端输入的登录账号名创建 admin 账号（昵称取渠道名称，角色组为推广渠道），回填 admin_id
func (s *PromotionChannelService) Create(ctx context.Context, tri *bindx.Tri[model.PromotionChannel], opts service.Options) error {
	code, err := s.ensureUniqueCode(ctx, tri.Model.Code)
	if err != nil {
		return err
	}
	tri.Model.Code = code

	email, err := s.ensureUniqueEmail(ctx, tri.Model.Username, "")
	if err != nil {
		return err
	}
	tri.Model.Username = email

	// 新增表单不携带等级，未提交时默认置 1 级（后续由充值结算、设置经验按门槛重算）
	if tri.Model.Level == nil {
		level := 1
		tri.Model.Level = &level
	}

	m := &tri.Model
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 与推广公司一致：先在同一事务内创建 admin 登录账号并回填 admin_id，保证账号与渠道记录原子创建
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
		return q.Create(ctx, m)
	})
}

// Update 覆写通用更新方法: 渠道编码不允许修改（丢弃提交的 code）；登录邮箱判重（排除自身）；密码字段已废弃，丢弃提交值避免旧客户端携 password 更新不存在的列；
// 同时剔除 transient 后台登录账号字段，改名时同步更新绑定 admin 账号的昵称，密码非空时同步修改绑定 admin 账号的密码（与推广公司一致）
func (s *PromotionChannelService) Update(ctx context.Context, tri *bindx.Tri[model.PromotionChannel], opts service.Options) error {
	// 编码在新增时生成后固定不变，编辑时无论提交什么都直接丢弃，维持库内原值
	delete(tri.Map, "code")
	// 登录密码列已从库中删除，丢弃历史客户端可能提交的明文密码，不再参与更新
	delete(tri.Map, "password")

	// 后台登录账号名与密码为 transient 字段不入库，需在更新前剔除；密码与名称用于改后同步绑定 admin 账号
	adminPassword, _ := tri.Map["admin_password"].(string)
	name, _ := tri.Map["name"].(string)
	delete(tri.Map, "admin_password")
	delete(tri.Map, "admin_username")

	// 登录邮箱仅在提交时判重（未提交则不校，遵循 map 更新的所见即所得），排除自身避免原邮箱回显时误判重复
	if submitted, ok := tri.Map["username"].(string); ok {
		email, err := s.ensureUniqueEmail(ctx, submitted, opts.PrimaryKeyValue)
		if err != nil {
			return err
		}
		tri.Map["username"] = email
	}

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

// Delete 覆写通用删除: 渠道名下仍存有正常状态用户时拒绝删除；
// 无法确认口径（业务库未连接 / 查询失败）同样拒绝，避免误删仍有用户的渠道；
// 删除时在同一事务内一并删除渠道关联的 admin 登录账号（与推广公司一致）
func (s *PromotionChannelService) Delete(ctx context.Context, opts service.Options) error {
	occupied, err := s.occupiedChannels(ctx, opts.PrimaryKeyValues)
	if err != nil {
		return err
	}
	if len(occupied) > 0 {
		return fmt.Errorf("渠道 %s 名下仍有用户，不允许删除", strings.Join(occupied, "、"))
	}
	if len(opts.PrimaryKeyValues) == 0 {
		return errors.New("请选择要删除的记录")
	}
	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 先查出待删渠道绑定的 admin_id，供删记录后同步删除账号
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

// occupiedChannels 返回目标渠道中仍存有正常状态用户的描述列表（形如「渠道名(编码) 有 N 个用户」），
// 无占用时返回空列表；编码为空的渠道在业务库不会有对应用户，直接跳过校验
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
		return nil, fmt.Errorf("业务库 %s 未配置，无法校验渠道下用户，本次不执行删除", repoUser.ExtraDBName)
	}

	counts, err := s.userRepo.CountNormalUsersByCodes(ctx, codes)
	if err != nil {
		return nil, fmt.Errorf("校验渠道用户失败: %w", err)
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

// ChannelLinkPrefix 读取渠道推广链接前缀（推广分组的 prefix_url 配置），未配置时返回空串
func (s *PromotionChannelService) ChannelLinkPrefix(ctx context.Context) (string, error) {
	cfg, err := s.configRepo.GetConfigsByGroup(ctx, promotionConfigGroup)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(cfg[configKeyChannelPrefixURL]), nil
}

// SetScore 按所选等级设置渠道经验: 以该等级的充值门槛覆盖渠道积分，并按等级表门槛重算渠道等级，
// 同时把本次变更写入积分变动日志表。整体在一个事务内完成，并对渠道行加锁，
// 避免并发调整导致日志中的「变更前/变更后」与实际行数据错位
func (s *PromotionChannelService) SetScore(ctx context.Context, pk string, levelID uint, memo string, adminID uint) error {
	memo = strings.TrimSpace(memo)
	if pk == "" {
		return errors.New("缺少渠道 ID")
	}
	if memo == "" {
		return errors.New("请填写调整原因")
	}

	return s.repo.DB().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 行锁读取待调整的渠道（泛型 API 未暴露 Clauses，此处使用传统 API）
		var channel model.PromotionChannel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&channel, "id = ?", pk).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("渠道不存在")
			}
			return err
		}

		// 数据权限: 仅能调整可见业务员（自身及下级）名下的渠道，锁行后再判避免与并发改派错位
		ids, unrestricted, err := s.visiblePromoterIDs(ctx, adminID)
		if err != nil {
			return err
		}
		if !unrestricted && !slices.Contains(ids, uint(channel.PromoterID)) {
			return errors.New("渠道不存在或无权操作")
		}

		level, err := gorm.G[model.PromotionLevel](tx).Where("id = ? AND status = ?", levelID, true).First(ctx)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("等级不存在或已禁用")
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

		now := time.Now().Unix()
		operator := int64(adminID)
		scoreLog := model.PromotionScoreLog{
			ChannelID:  int64(channel.ID),
			Score:      after - before,
			Before:     before,
			After:      after,
			Memo:       &memo,
			AdminID:    &operator,
			Createtime: &now,
		}
		return gorm.G[model.PromotionScoreLog](tx).Create(ctx, &scoreLog)
	})
}

// ensureUniqueCode 校验并归一化新增提交的渠道编码：留空时自动生成 6 位大写字母+数字编码直至全表唯一；
// 指定时查重，与库内已有记录重复则报错
func (s *PromotionChannelService) ensureUniqueCode(ctx context.Context, submitted *string) (*string, error) {
	var code string
	if submitted != nil {
		code = strings.TrimSpace(*submitted)
	}

	if code == "" {
		// 自动生成：碰撞重试设上限，避免异常数据下死循环
		generated, err := s.generateUniqueCode(ctx)
		if err != nil {
			return nil, err
		}
		code = generated
		return &code, nil
	}

	exists, err := s.codeTaken(ctx, code)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.New("渠道编码已存在，请重新打开表单自动生成")
	}
	return &code, nil
}

// GenerateCode 生成一个当前全表唯一的渠道编码，供前端点击新增时预览展示
// 提交时仍会走 Create 的判重兜底，避免预览生成后到他处落库之间的并发碰撞
func (s *PromotionChannelService) GenerateCode(ctx context.Context) (string, error) {
	return s.generateUniqueCode(ctx)
}

// generateUniqueCode 循环生成候选编码直至未被库内已有记录占用，碰撞重试设上限避免死循环
func (s *PromotionChannelService) generateUniqueCode(ctx context.Context) (string, error) {
	for i := 0; i < 20; i++ {
		candidate := random.ChannelCode(channelCodeLength)
		exists, err := s.codeTaken(ctx, candidate)
		if err != nil {
			return "", err
		}
		if !exists {
			return candidate, nil
		}
	}
	return "", errors.New("渠道编码生成失败，请重试")
}

// codeTaken 检查编码是否已被库内已有渠道占用（trim 后精确匹配）
func (s *PromotionChannelService) codeTaken(ctx context.Context, code string) (bool, error) {
	count, err := gorm.G[model.PromotionChannel](s.repo.DB()).Where("code = ?", code).Count(ctx, "id")
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ensureUniqueEmail 归一化并校验登录邮箱：trim 后为空则报错，格式非法则报错，与库内已有渠道重复则报错，
// 返回归一后的邮箱供入库。excludePK 非空时排除该行自身，供编辑时保留原邮箱回显；
// username 列已建唯一索引，此处预查只是为了把 1062 数据库报错换成可读提示，并发极端碰撞仍由索引兜底
func (s *PromotionChannelService) ensureUniqueEmail(ctx context.Context, submitted, excludePK string) (string, error) {
	email := strings.TrimSpace(submitted)
	if email == "" {
		return "", errors.New("登录邮箱不能为空")
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return "", fmt.Errorf("登录邮箱格式不正确: %s", email)
	}

	query := gorm.G[model.PromotionChannel](s.repo.DB()).Where("username = ?", email)
	if excludePK != "" {
		query = query.Where("id <> ?", excludePK)
	}

	count, err := query.Count(ctx, "id")
	if err != nil {
		return "", err
	}
	if count > 0 {
		return "", fmt.Errorf("登录邮箱已存在: %s", email)
	}
	return email, nil
}
