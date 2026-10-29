package auth

import (
	"context"

	"github.com/ai-go-hub/ai-go-admin/internal/handler"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcAuth "github.com/ai-go-hub/ai-go-admin/internal/service/admin/auth"
	"github.com/ai-go-hub/ai-go-admin/pkg/tree"

	"github.com/gin-gonic/gin"
)

// AuthAdminRuleHandler 菜单和权限规则管理控制器
type AuthAdminRuleHandler struct {
	*handler.Handler[model.AdminRule]
	svc *svcAuth.AuthAdminRuleService
}

// NewAuthAdminRuleHandler 创建菜单和权限规则管理控制器实例
func NewAuthAdminRuleHandler(svc *svcAuth.AuthAdminRuleService) *AuthAdminRuleHandler {
	return &AuthAdminRuleHandler{
		Handler: handler.NewHandler(svc,
			handler.WithAdapter(handler.Adapter{
				// 定义控制器层的数据适配器（就不需要重写控制器层的 List 方法了）
				List: func(ctx context.Context, data any, opts service.Options) (any, error) {
					rules, ok := data.([]model.AdminRule)
					if !ok {
						return data, nil
					}

					// 非中文请求下，标题输出多语言中对应的译文
					lang := langFrom(opts)
					ruleData := make([]map[string]any, len(rules))
					for i := range rules {
						ruleData[i] = rules[i].ToMap()
						ruleData[i]["title"] = rules[i].TitleIn(lang)
					}

					if opts.Selector {
						return tree.Render(ruleData, "id", "pid", "title"), nil
					} else {
						return tree.Build(ruleData, "id", "pid", "children"), nil
					}
				},
			}),
			handler.WithExtension(func(c *gin.Context) any {
				return &svcAuth.AuthExtension{
					// 避免 HTTP 层的中间件侵入到服务层，此处显式传递为扩展参数
					AdminSession: middleware.GetAdmin(c),
					Lang:         httpx.Language(c),
				}
			}),
			handler.WithOmitFields(handler.ActionFields{
				Update: []string{"id", "children"},
			}),
		),
		svc: svc,
	}
}

// langFrom 从扩展参数中取出当前请求语言标识，无扩展数据时返回空串
func langFrom(opts service.Options) string {
	ext, ok := opts.Extension.(*svcAuth.AuthExtension)
	if !ok {
		return ""
	}
	return ext.Lang
}

// RegisterRoutes 注册路由
func (h *AuthAdminRuleHandler) RegisterRoutes(group *gin.RouterGroup) {
	handler.RegisterBaseRoutes(h, group)
}
