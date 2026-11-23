// Package api 代理端（/api）业务逻辑层
// 账号主体为代理（promotion_agent，经业务库第三方绑定表 openid 登录，邮箱验证码登录已停用），仅登录认证，
// 所有数据查询以会话中的代理身份恒定限定，天然不存在越权视角
package api

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// whereScope 构建单个参数化 WHERE 条件 Scope（表达式走占位符，无注入面）
func whereScope(cond string, args ...any) func(*gorm.Statement) {
	return func(stmt *gorm.Statement) {
		stmt.AddClause(clause.Where{Exprs: []clause.Expression{gorm.Expr(cond, args...)}})
	}
}

// normalizePage 归一分页参数，口径与泛型基类一致（首页 1、默认每页 10、单页上限 100）
func normalizePage(page, limit int) (int, int) {
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	return page, limit
}
