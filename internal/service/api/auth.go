package api

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const defaultChannelExpireHours = 72 // 代理端 token 默认有效期（小时），配置缺失时兜底

// AuthService 代理端三方认证服务（登录 / 注销）
type AuthService struct {
	agentRepo     *repoPromotion.PromotionAgentRepository
	userThirdRepo *repoUser.UserThirdRepository
	// 用户仓储无状态（统一基于 extra db），在构造内自行装配，避免构造参数膨胀
	userRepo *repoUser.UserRepository
}

// NewAuthService 创建代理端三方认证服务实例
func NewAuthService(agentRepo *repoPromotion.PromotionAgentRepository, userThirdRepo *repoUser.UserThirdRepository) *AuthService {
	return &AuthService{
		agentRepo:     agentRepo,
		userThirdRepo: userThirdRepo,
		userRepo:      repoUser.NewUserRepository(),
	}
}

// Login 以三方 openid 登录：查业务库第三方绑定表取 openid 绑定的平台用户 ID，
// 再校验主库存在绑定该用户 ID 的代理，命中即签发代理端登录令牌；
// lang 取自请求头，为有效界面语言时随登录写入代理记录，为空或无效时保留原值
func (s *AuthService) Login(ctx context.Context, openid, lang string) (*dto.AgentLoginResponse, error) {
	openid = strings.TrimSpace(openid)

	userID, err := s.userThirdRepo.GetUserIDByOpenID(ctx, openid)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("third-party account is not bound to a platform user")
		}
		return nil, errors.New("query third-party binding failed")
	}
	if userID <= 0 {
		return nil, errors.New("third-party account is not bound to a platform user")
	}

	agent, err := s.findByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !agent.Status {
		return nil, errors.New("account has been disabled")
	}

	// 界面语言随登录同步落库，仅写入有效值
	if v := normalizeAgentLang(lang); v != "" {
		if err := s.agentRepo.Update(ctx, map[string]any{"lang": v}, repository.Options{
			PrimaryKeyValue: strconv.FormatUint(uint64(agent.ID), 10),
		}); err != nil {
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
		UserID:    agent.ID,
		CreatedAt: time.Now(),
		ExpiredAt: expiredAt,
	}); err != nil {
		return nil, errors.New("failed to save token")
	}

	resp := &dto.AgentLoginResponse{
		Token:     tokenStr,
		ExpiredAt: expiredAt.Format(time.DateTime),
	}
	// 昵称 / 头像仅供前端展示，取不到时不阻断登录
	if user, err := s.userRepo.Get(ctx, repository.Options{
		PrimaryKeyValue: strconv.FormatInt(userID, 10),
		SelectFields:    []string{"nickname", "avatar"},
	}); err == nil {
		resp.Nickname = strings.TrimSpace(user.Nickname)
		resp.Avatar = strings.TrimSpace(user.Avatar)
	}
	return resp, nil
}

// Logout 注销当前代理令牌
func (s *AuthService) Logout(ctx context.Context, tokenStr string) error {
	return token.Manager().Delete(ctx, tokenStr)
}

// findByUserID 查询绑定指定平台用户 ID 的代理
func (s *AuthService) findByUserID(ctx context.Context, userID int64) (*model.PromotionAgent, error) {
	agent, err := s.agentRepo.Get(ctx, repository.Options{
		Scopes: []func(*gorm.Statement){whereScope("user_id = ?", userID)},
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("no login permission")
		}
		return nil, err
	}
	return agent, nil
}
