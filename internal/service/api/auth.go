package api

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/mail"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoCommon "github.com/ai-go-hub/ai-go-admin/internal/repository/common"
	"github.com/ai-go-hub/ai-go-admin/pkg/random"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// 邮箱验证码参数：一次性消费，重复发送带冷却，验证码本身限时有效
const (
	emailCodeType             = "channel_email_code" // captchas 表中的验证码类型标识
	emailCodeTTL              = 10 * time.Minute     // 验证码有效期
	emailCodeInterval         = 60 * time.Second     // 同一账号重发冷却
	defaultChannelExpireHours = 72                   // 业务员 token 默认有效期（小时），配置缺失时兜底
)

// AuthService 业务员端认证服务（发码 / 登录 / 注销）
type AuthService struct {
	channelRepo *repoPromotion.PromotionChannelRepository
	captchaRepo *repoCommon.CaptchaRepository
}

// NewAuthService 创建业务员端认证服务实例
func NewAuthService(channelRepo *repoPromotion.PromotionChannelRepository, captchaRepo *repoCommon.CaptchaRepository) *AuthService {
	return &AuthService{channelRepo: channelRepo, captchaRepo: captchaRepo}
}

// SendEmailCode 向业务员登录邮箱发送 6 位数字登录验证码
// 账号不存在同样直接报错（业务员端账号有限，明确提示利于找回；如需防枚举可改为统一成功话术）
func (s *AuthService) SendEmailCode(ctx context.Context, email string) error {
	email = strings.TrimSpace(email)

	channel, err := s.findByEmail(ctx, email)
	if err != nil {
		return err
	}
	if !channel.Status {
		return errors.New("账号已被禁用")
	}

	key := codeKey(email)

	// 冷却校验：存在未过期且在冷却期内的验证码时拒绝重发
	record, err := s.captchaRepo.GetByKey(ctx, key)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("查询验证码状态失败")
	}
	if record != nil && time.Since(record.CreatedAt) < emailCodeInterval {
		return errors.New("验证码发送过于频繁，请稍后再试")
	}

	// 生成并存储验证码（入库仅存 SHA256，明文只随邮件下发）；先清旧码再写新码（key 为主键）
	code := strconv.Itoa(random.Int(100000, 1000000))
	now := time.Now()
	if err := s.captchaRepo.DeleteByKey(ctx, key); err != nil {
		return errors.New("重置验证码失败")
	}
	if err := s.captchaRepo.Save(ctx, &model.Captcha{
		Key:       key,
		Type:      emailCodeType,
		Code:      sha256Hex(code),
		CreatedAt: now,
		ExpiredAt: now.Add(emailCodeTTL),
	}); err != nil {
		return errors.New("保存验证码失败")
	}

	body := fmt.Sprintf(
		"<p>您的登录验证码为：<b style=\"font-size:20px;\">%s</b></p>"+
			"<p>验证码 %d 分钟内有效，仅限本次登录使用。</p>"+
			"<p>如非本人操作，请忽略本邮件。</p>",
		code, int(emailCodeTTL.Minutes()),
	)
	if err := mail.Send(email, "【"+config.Get().App.Name+"】登录验证码", body); err != nil {
		// 发信失败同步作废刚落库的验证码，避免邮件未达但码却可用的悬挂状态
		_ = s.captchaRepo.DeleteByKey(context.Background(), key)
		return err
	}
	return nil
}

// Login 校验邮箱验证码，通过后签发业务员登录令牌（验证码一次性消费）；配置了万能码时跳过校验
func (s *AuthService) Login(ctx context.Context, email, code string) (*dto.ChannelLoginResponse, error) {
	email = strings.TrimSpace(email)

	channel, err := s.findByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if !channel.Status {
		return nil, errors.New("账号已被禁用")
	}

	// 万能码（配置 token.master_code，仅供调试）：仅当配置非空且与传入码相等时放行，无需先调用发码接口
	if master := strings.TrimSpace(config.Get().Token.MasterCode); master == "" || master != strings.TrimSpace(code) {
		if err := s.consumeEmailCode(ctx, codeKey(email), code); err != nil {
			return nil, err
		}
	}

	// 签发令牌（UUID v7，与管理员登录口径一致；入库前由 token 服务做 SHA256）
	tokenStr := uuid.Must(uuid.NewV7()).String()
	expireHours := config.Get().Token.Expire.Channel
	if expireHours <= 0 {
		expireHours = defaultChannelExpireHours
	}
	expiredAt := time.Now().Add(time.Duration(expireHours) * time.Hour)
	if err := token.Manager().Create(ctx, &model.Token{
		Token:     tokenStr,
		Type:      token.TypeChannelLogin,
		UserID:    channel.ID,
		CreatedAt: time.Now(),
		ExpiredAt: expiredAt,
	}); err != nil {
		return nil, errors.New("保存令牌失败")
	}

	return &dto.ChannelLoginResponse{
		Token:     tokenStr,
		ExpiredAt: expiredAt.Format(time.DateTime),
	}, nil
}

// Logout 注销当前业务员令牌
func (s *AuthService) Logout(ctx context.Context, tokenStr string) error {
	return token.Manager().Delete(ctx, tokenStr)
}

// consumeEmailCode 校验邮箱验证码并一次性消费，未通过时返回可读错误
func (s *AuthService) consumeEmailCode(ctx context.Context, key, code string) error {
	record, err := s.captchaRepo.GetByKey(ctx, key)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("查询验证码失败")
	}
	if record == nil || record.Type != emailCodeType || time.Now().After(record.ExpiredAt) {
		return errors.New("验证码已失效，请重新获取")
	}
	if sha256Hex(code) != record.Code {
		return errors.New("验证码错误")
	}

	// 一次性消费：删除失败时不放行，避免同一验证码重复使用
	deleted, err := s.captchaRepo.DeleteByKeyCounted(ctx, key, emailCodeType)
	if err != nil || deleted == 0 {
		return errors.New("验证码已失效，请重新获取")
	}
	return nil
}

// findByEmail 按登录邮箱查询业务员；username（登录邮箱）列已废弃删除，条件置为恒假，
// 邮箱验证码登录随之停用，统一按「账号不存在」返回（其余接口与存量令牌校验不受影响）
func (s *AuthService) findByEmail(ctx context.Context, email string) (*model.PromotionChannel, error) {
	channel, err := s.channelRepo.Get(ctx, repository.Options{
		Scopes: []func(*gorm.Statement){whereScope("1 = 0")},
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("账号不存在")
		}
		return nil, err
	}
	return channel, nil
}

// codeKey 由邮箱生成验证码存储键（统一小写后哈希，恰为 64 字符匹配键列长度）
func codeKey(email string) string {
	return sha256Hex(strings.ToLower(email))
}

// sha256Hex 返回 raw 的 SHA256 十六进制字符串
func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", sum)
}
