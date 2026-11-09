package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/token"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"

	"github.com/gin-gonic/gin"
)

// 上下文中存储业务员会话信息的键
const CtxChannelKey = "channel"

// ChannelAuth 业务员端认证中间件，未登录时阻断请求
// 业务员端接口仅做登录认证（不设权限节点），数据范围由会话中的业务员身份在服务层恒定限定
func ChannelAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		session, msg := extractChannel(c)
		if session != nil {
			c.Set(CtxChannelKey, session)
			c.Next()
		} else {
			httpx.Fail(c,
				httpx.WithMessage(msg),
				httpx.WithCode(http.StatusUnauthorized),
				httpx.WithData(gin.H{"type": FlagNeedLogin}),
			)
			c.Abort()
		}
	}
}

// GetChannel 从上下文中取出业务员会话信息，未登录时返回 nil
func GetChannel(c *gin.Context) *dto.ChannelSession {
	session, ok := c.Get(CtxChannelKey)
	if !ok {
		return nil
	}
	return session.(*dto.ChannelSession)
}

// extractChannel 提取并验证业务员登录令牌，返回 (会话信息, 错误消息)
func extractChannel(c *gin.Context) (*dto.ChannelSession, string) {
	// 提取请求 token
	authHeader := c.GetHeader("authorization")

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return nil, "请先登录"
	}

	// 校验令牌
	tk, err := token.Manager().Get(c.Request.Context(), parts[1])
	if err != nil || tk == nil || time.Now().After(tk.ExpiredAt) {
		return nil, "身份认证令牌失效，请重新登录"
	}

	// 仅允许业务员登录类型的令牌，避免管理员令牌越权访问业务员端接口
	if tk.Type != token.TypeChannelLogin {
		return nil, "请重新登录"
	}

	// 查询业务员信息（以会话时刻为准取最新数据，禁用 / 删除后立即生效）
	channelRepo := repoPromotion.NewPromotionChannelRepository()
	channel, err := channelRepo.Get(c, repository.Options{
		PrimaryKeyValue: strconv.FormatUint(uint64(tk.UserID), 10),
	})
	if err != nil {
		return nil, "请重新登录"
	}

	// 检查账号状态
	if !channel.Status {
		return nil, "账号已被禁用"
	}

	return &dto.ChannelSession{PromotionChannel: channel, Token: parts[1]}, ""
}
