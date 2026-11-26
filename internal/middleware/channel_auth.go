package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/i18n"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"

	"github.com/gin-gonic/gin"
)

// 上下文中存储代理会话信息的键
const CtxAgentKey = "agent"

// AgentAuth 代理端认证中间件，未登录时阻断请求
// 代理端接口仅做登录认证（不设权限节点），数据范围由会话中的代理身份在服务层恒定限定
func AgentAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		session, msgKey := extractAgent(c)
		if session != nil {
			c.Set(CtxAgentKey, session)
			c.Next()
		} else {
			httpx.Fail(c,
				httpx.WithMsgKey(msgKey),
				httpx.WithCode(http.StatusUnauthorized),
				httpx.WithData(gin.H{"type": FlagNeedLogin}),
			)
			c.Abort()
		}
	}
}

// GetAgent 从上下文中取出代理会话信息，未登录时返回 nil
func GetAgent(c *gin.Context) *dto.AgentSession {
	session, ok := c.Get(CtxAgentKey)
	if !ok {
		return nil
	}
	return session.(*dto.AgentSession)
}

// extractAgent 提取并验证代理登录令牌，返回 (会话信息, 语言包 key)
func extractAgent(c *gin.Context) (*dto.AgentSession, string) {
	// 提取请求 token
	authHeader := c.GetHeader("authorization")

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return nil, i18n.KeyPleaseLogInFirst
	}

	// 校验令牌
	tk, err := token.Manager().Get(c.Request.Context(), parts[1])
	if err != nil || tk == nil || time.Now().After(tk.ExpiredAt) {
		return nil, i18n.KeyTokenInvalidOrExpired
	}

	// 仅允许代理端登录类型的令牌，避免管理员令牌越权访问代理端接口
	if tk.Type != token.TypeChannelLogin {
		return nil, i18n.KeyPleaseLogInAgain
	}

	// 查询代理信息（以会话时刻为准取最新数据，禁用 / 删除后立即生效）
	agentRepo := repoPromotion.NewPromotionAgentRepository()
	agent, err := agentRepo.Get(c, repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(tk.UserID), 10),
	})
	if err != nil {
		return nil, i18n.KeyPleaseLogInAgain
	}

	// 检查账号状态
	if !agent.Status {
		return nil, i18n.KeyAccountDisabled
	}

	return &dto.AgentSession{PromotionAgent: agent, Token: parts[1]}, ""
}
