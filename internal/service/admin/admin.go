package admin

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/captcha"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/twofa"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoAdmin "github.com/ai-go-hub/ai-go-admin/internal/repository/admin"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcCrud "github.com/ai-go-hub/ai-go-admin/internal/service/admin/crud"
	"github.com/ai-go-hub/ai-go-admin/pkg/tree"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// AdminService 管理员服务，嵌入通用服务接口并扩展自定义方法
type AdminService struct {
	service.IService[model.Admin]
	repo       *repoAdmin.AdminRepository
	configRepo *repoCommon.ConfigRepository
}

// NewAdminService 创建管理员服务实例
func NewAdminService(repo *repoAdmin.AdminRepository, configRepo *repoCommon.ConfigRepository) *AdminService {
	return &AdminService{
		IService:   service.NewService(repo),
		repo:       repo,
		configRepo: configRepo,
	}
}

// errWrongCredentials 统一的登录失败文案: 用户名不存在、密码错误均返回同一错误，避免用户名枚举
var errWrongCredentials = errors.New("incorrect username or password")

// 管理员登录安全参数
const (
	// maxLoginFailures 连续登录失败次数阈值，达到后锁定账号
	maxLoginFailures = 10
	// loginLockDuration 连续登录失败的累计窗口，同时也是账号锁定时长
	loginLockDuration = 24 * time.Hour
)

// Login 管理员登录
func (s *AdminService) Login(ctx context.Context, req *dto.LoginRequest, clientIP string) (*dto.LoginResponse, error) {
	if config.Get().Captcha.Switches.AdminLogin {
		if ok, err := captcha.Check(req.Captcha, true); !ok {
			return nil, fmt.Errorf("incorrect captcha: %w", err)
		}
	}

	// 根据用户名查询管理员
	admin, err := s.repo.FindByUsername(ctx, req.Username)
	if err != nil {
		// 用户名不存在时也执行一次等价开销的 bcrypt 运算，抹平与真实密码比对的响应时间差异。
		// cost 与创建密码时一致；bcrypt 仅处理前 72 字节，超长部分截断，
		// 否则 GenerateFromPassword 对超长密码会直接报错跳过运算，时间差异重现
		password := []byte(req.Password)
		if len(password) > 72 {
			password = password[:72]
		}
		_, _ = bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
		return nil, errWrongCredentials
	}

	// 失败窗口过期判断：距上次登录尝试超过锁定时长则清零失败计数重新累计
	if admin.LoginFailure > 0 && admin.LastLoginAt != nil && time.Since(*admin.LastLoginAt) > loginLockDuration {
		_ = s.repo.ResetLoginFailure(ctx, admin.ID)
		admin.LoginFailure = 0
	}

	// 锁定中直接拒绝：不校验密码、不写库，时间锚点保持冻结，锁定时长固定为 loginLockDuration；
	// 窗口过期后上方已清零计数，自然放行。
	if admin.LoginFailure >= maxLoginFailures {
		return nil, errors.New("too many requests, please try another day")
	}

	// 验证密码
	if err := bcrypt.CompareHashAndPassword([]byte(admin.Password), []byte(req.Password)); err != nil {
		// 记录失败次数并刷新时间锚点，达到阈值后锚点冻结，账号进入锁定
		_ = s.repo.RecordLoginFailure(ctx, admin.ID, clientIP, maxLoginFailures)
		return nil, errWrongCredentials
	}

	// 检查账号状态
	if admin.Status == "disable" {
		return nil, errors.New("account has been disabled")
	}

	// Google 验证器二次验证分流（配置开关 totp.enabled 关闭时直接登录）：
	// 密钥非空即视为已绑定；已绑定但未传码时返回 need_code 标志，由前端补填动态码后重新提交；
	// 已绑定且传码则校验；未绑定时进入首次绑定流程（预登录票据，确认成功才发令牌）
	if config.Get().Totp.Enabled {
		if admin.TotpSecret != "" {
			if req.Code == "" {
				return &dto.LoginResponse{NeedCode: true}, nil
			}
			if !twofa.Verify(admin.TotpSecret, req.Code) {
				// 动态码错误并入登录失败计数，与密码错误同享锁定阈值
				_ = s.repo.RecordLoginFailure(ctx, admin.ID, clientIP, maxLoginFailures)
				return nil, errors.New("invalid dynamic code, please fetch a new one and retry")
			}
		} else {
			return s.startTotpBinding(ctx, admin, req.Remember)
		}
	}

	return s.issueLoginToken(ctx, admin, req.Remember, clientIP)
}

// errTotpCodeWrong 绑定确认阶段动态码错误的统一文案
var errTotpCodeWrong = errors.New("invalid dynamic code, please fetch a new one and retry")

// LoginConfirm 首次绑定 Google 验证器确认：校验动态码，成功后密钥落库并完成登录
func (s *AdminService) LoginConfirm(ctx context.Context, req *dto.LoginConfirmRequest, clientIP string) (*dto.LoginResponse, error) {
	if !config.Get().Totp.Enabled {
		return nil, errors.New("Google authenticator 2FA is not enabled")
	}

	store := twofa.StoreInstance()
	ticket, ok := store.Get(req.Ticket)
	if !ok {
		return nil, twofa.ErrTicketInvalid
	}
	if ticket.Attempt >= twofa.MaxTicketAttempts {
		store.Delete(req.Ticket)
		return nil, twofa.ErrTicketExhausted
	}

	if !twofa.Verify(ticket.Secret, req.Code) {
		// 失败计数回写，次数用尽作废票据，防止 6 位码在线碰撞
		ticket.Attempt++
		if ticket.Attempt >= twofa.MaxTicketAttempts {
			store.Delete(req.Ticket)
			return nil, twofa.ErrTicketExhausted
		}
		store.Put(ticket)
		return nil, errTotpCodeWrong
	}

	admin, err := s.repo.Get(ctx, repository.Options{PrimaryKeyValue: strconv.FormatUint(uint64(ticket.AdminID), 10)})
	if err != nil {
		return nil, errors.New("admin not found")
	}
	if admin.Status == "disable" {
		return nil, errors.New("account has been disabled")
	}

	// 票据一次性消费：先作废再落库，避免并发重放同一票据
	store.Take(req.Ticket)
	if err := s.repo.BindTotp(ctx, ticket.AdminID, ticket.Secret); err != nil {
		return nil, errors.New("failed to save authenticator binding")
	}

	return s.issueLoginToken(ctx, admin, ticket.Remember, clientIP)
}

// ResetTotp 重置指定管理员的 Google 验证器绑定，仅限超级管理员操作。
// 不能重置自己的绑定（如需解除自身绑定应由其他超管账号操作，避免唯一超管误操作后无人可重置），
// 重置后目标账号下次登录重新走绑定流程
func (s *AdminService) ResetTotp(ctx context.Context, operator *dto.AdminSession, targetID uint) error {
	if operator == nil {
		return errors.New("not logged in")
	}

	super, err := permission.New().IsSuperAdmin(ctx, operator.ID)
	if err != nil || !super {
		return errors.New("only super admins can reset Google authenticator binding")
	}
	if targetID == operator.ID {
		return errors.New("cannot reset your own binding, ask another super admin")
	}

	return s.repo.ResetTotp(ctx, targetID)
}

// startTotpBinding 发起首次绑定：生成密钥写入内存票据，下发扫码物料，密钥确认成功后才落库
func (s *AdminService) startTotpBinding(ctx context.Context, admin *model.Admin, remember bool) (*dto.LoginResponse, error) {
	binding, err := twofa.NewBinding(admin.Username)
	if err != nil {
		return nil, errors.New("failed to generate authenticator secret")
	}

	ticketID := twofa.StoreInstance().Put(&twofa.Ticket{
		AdminID:  admin.ID,
		Secret:   binding.Secret,
		Remember: remember,
	})

	adminDTO, err := dto.NewAdmin(admin)
	if err != nil {
		return nil, errors.New("failed to convert data to DTO")
	}
	return &dto.LoginResponse{
		Admin:    adminDTO,
		NeedBind: true,
		Ticket:   ticketID,
		Secret:   binding.Secret,
		QR:       binding.QR,
	}, nil
}

// issueLoginToken 生成并写入登录令牌，返回完整登录响应（密码 + 二次验证均通过后调用）
func (s *AdminService) issueLoginToken(ctx context.Context, admin *model.Admin, remember bool, clientIP string) (*dto.LoginResponse, error) {
	// 更新登录信息
	_ = s.repo.UpdateLoginInfo(ctx, admin.ID, clientIP)

	// 使用 UUID v7 生成令牌
	tokenStr := uuid.Must(uuid.NewV7()).String()

	// 计算过期时间
	expireCfg := config.Get().Token.Expire
	expiredAt := time.Now().Add(time.Duration(expireCfg.Admin) * time.Hour)
	if remember {
		expiredAt = time.Now().Add(time.Duration(expireCfg.AdminRemember) * time.Hour)
	}

	// 创建令牌
	tk := &model.Token{
		Token:     tokenStr,
		Type:      token.TypeAdminLogin,
		UserID:    admin.ID,
		CreatedAt: time.Now(),
		ExpiredAt: expiredAt,
	}
	if err := token.Manager().Create(ctx, tk); err != nil {
		return nil, errors.New("failed to save token")
	}

	adminDTO, err := dto.NewAdmin(admin)
	if err != nil {
		return nil, errors.New("failed to convert data to DTO")
	}
	return &dto.LoginResponse{Admin: adminDTO, Token: tokenStr}, nil
}

// Logout 注销当前管理员令牌
func (s *AdminService) Logout(ctx context.Context, tokenStr string) error {
	return token.Manager().Delete(ctx, tokenStr)
}

// Init 后台初始化数据聚合
func (s *AdminService) Init(ctx context.Context, adminSession *dto.AdminSession) (*dto.InitResponse, error) {
	// 1. 站点配置
	configSiteNames := []string{"name", "record_number", "ps_record_number", "version"}
	siteConfig, err := s.configRepo.GetConfigs(ctx, configSiteNames)
	if err != nil {
		return nil, err
	}
	siteConfig["timezone"] = config.Get().App.Timezone
	siteConfig["cdn_url"] = config.Get().CDN.URL
	siteConfig["cdn_url_params"] = config.Get().CDN.URLParams

	// 2. 当前管理员拥有的权限规则（菜单）列表
	perm := permission.New()
	rules, err := perm.GetRules(ctx, adminSession.ID, new(permission.RuleStatusEnabled))
	if err != nil {
		return nil, err
	}

	// 将菜单规则列表转为树状结构
	ruleData := make([]map[string]any, len(rules))
	for i := range rules {
		ruleData[i] = rules[i].ToMap()
	}
	ruleTree := tree.Build(ruleData, "id", "pid", "children")

	// 3. 是否为超级管理员
	super, err := perm.IsSuperAdmin(ctx, adminSession.ID)
	if err != nil {
		return nil, err
	}

	// 内置菜单：「CRUD代码生成」不再入库到菜单规则表，改由 crud.enabled 开关控制。
	// 仅对超级管理员注入（菜单规则已删除，子管理员无对应权限节点，注入也无法通过验权）；
	// 在建树完成后追加到根列表末尾，既不参与 id/pid 关系运算，也与原种子数据中该菜单权重最低
	// （排在系统菜单之后）的展示顺序一致
	if config.Get().CRUD.Enabled && super {
		ruleTree = append(ruleTree, svcCrud.BuiltinMenu())
	}

	// 4. 将 AdminSession 内的 *model.Admin 转换为 DTO，转换期间会格式化时间
	adminDTO, err := dto.NewAdmin(adminSession.Admin)
	if err != nil {
		return nil, errors.New("failed to convert data to DTO")
	}

	return &dto.InitResponse{
		Admin:      adminDTO,
		Super:      super,
		SiteConfig: siteConfig,
		Rules:      ruleTree,
	}, nil
}
