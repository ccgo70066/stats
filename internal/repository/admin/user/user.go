package user

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ExtraDBName 用户数据所在的额外数据库实例名（对应配置 database.extra 的条目名）
const ExtraDBName = "mysql_one"

// 联查表别名
const (
	userAlias     = "u"
	businessAlias = "b"
	recoveryAlias = "rec"
	countryAlias  = "ca"
)

// queryColumns 对外字段名 → 联查列，未收录的字段将被静默忽略（字段名不直接拼 SQL，防注入）
var queryColumns = map[string]string{
	"id":             userAlias + ".id",
	"type":           userAlias + ".type",
	"status":         userAlias + ".status",
	"nickname":       userAlias + ".nickname",
	"mobile":         userAlias + ".mobile",
	"email":          userAlias + ".email",
	"agent_id":       userAlias + ".agent_id",
	"is_agent":       userAlias + ".is_agent",
	"channel_code":   userAlias + ".channel_code",
	"join_time":      userAlias + ".join_time",
	"login_time":     userAlias + ".login_time",
	"total_recharge": businessAlias + ".total_recharge",
	"amount":         businessAlias + ".amount",
	"balance":        businessAlias + ".amount",
}

// userFuzzyIntColumns 允许按片段模糊匹配的整型列：命中这些列的 LIKE 条件会先把列转为文本再比较，
// 使整型 ID 也能按键值片段模糊命中（转换细节见 repository.LikeTextCol）
var userFuzzyIntColumns = map[string]struct{}{"id": {}, "agent_id": {}}

// Filter 一条列表过滤条件，Operator 必须是已完成别名解析的 SQL 操作符
type Filter struct {
	Field    string
	Operator string
	Value    any
}

// FilterGroup 过滤条件组，组内按 Or 决定 AND / OR 连接，组间恒定 AND
type FilterGroup struct {
	Filters []Filter
	Or      bool
}

// ListQuery 用户列表联查参数
type ListQuery struct {
	Groups []FilterGroup
	// Types 用户类型白名单（如仅普通用户与主播），非 nil 时追加 type IN 过滤
	// 类型由服务层给定，不接受前端覆盖
	Types []int
	// ChannelCodes 业务员编码白名单，非 nil 时追加 channel_code IN 过滤
	// nil 表示不限制（超管），空切片表示无任何可见业务员
	ChannelCodes []string
	SortField    string
	SortDesc     bool
	Page         int
	Limit        int
}

// UserRepository 业务库用户仓储
type UserRepository struct {
	*repository.Repository[biz.User]
}

// NewUserRepository 创建业务库用户仓储实例（数据库实例为 database.extra 中的 mysql_one）
func NewUserRepository() *UserRepository {
	return &UserRepository{
		Repository: repository.NewRepository[biz.User](
			repository.WithDB(database.ExtraDB(ExtraDBName)),
		),
	}
}

// CountByAgent 统计绑定指定代理的用户数，排除代理自身的主账号（id = agent_id）；since / until 非空时按 join_time 闭开区间 [since, until) 限定新增时间
func (r *UserRepository) CountByAgent(ctx context.Context, agentID int64, since, until *time.Time) (int64, error) {
	q := gorm.G[biz.User](r.DB().WithContext(ctx)).Where("agent_id = ? AND id <> agent_id", agentID)
	if since != nil {
		q = q.Where("join_time >= ?", *since)
	}
	if until != nil {
		q = q.Where("join_time < ?", *until)
	}
	return q.Count(ctx, "id")
}

// CountStatSubUsersOfAgent 按主后台代理日统计（aa_stat_agent_daily）口径统计下级总数：
// 剔除机器人类型与已删除用户、排除自引用，until 非空时只计注册日早于该时点的用户
// 与 CountByAgent 的区别在于额外剔除机器人与删号，新增代理补建基线行时须与主后台小时任务数字一致
func (r *UserRepository) CountStatSubUsersOfAgent(ctx context.Context, agentID int64, until *time.Time) (int64, error) {
	q := gorm.G[biz.User](r.DB().WithContext(ctx)).
		Where("agent_id = ? AND id <> agent_id", agentID).
		Where("type NOT IN ?", []int{biz.UserTypeRobot, biz.UserTypeBattleRobot}).
		Where("status <> -1")
	if until != nil {
		q = q.Where("join_time < ?", *until)
	}
	return q.Count(ctx, "id")
}

// ListRows 联查用户列表并返回行数据与总数
// 泛型 API 的 Joins 仅支持 Schema 关联，此处查询目标是跨表结果集（dto.UserRow），故使用传统 API 拼装
// 方法名避开基类的 List，以免破坏 IRepository 的接口实现
func (r *UserRepository) ListRows(ctx context.Context, q ListQuery) ([]dto.UserRow, int64, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Limit < 1 {
		q.Limit = 10
	}

	base := func() *gorm.DB {
		tx := r.DB().WithContext(ctx).
			Table(r.Quote(biz.User{}.TableName()) + " AS " + userAlias).
			Joins(r.listJoins())

		for _, g := range q.Groups {
			exprs := make([]clause.Expression, 0, len(g.Filters))
			for _, f := range g.Filters {
				col, ok := queryColumns[f.Field]
				if !ok {
					continue
				}
				op := normalizeLike(f.Operator, r.DB().Dialector.Name())
				// 整型列（如 ID）参与模糊匹配时先按方言转为文本，避免整型与模式串直接比较
				if _, isInt := userFuzzyIntColumns[f.Field]; isInt && repository.IsLikeOp(op) {
					col = repository.LikeTextCol(col, r.DB().Dialector.Name())
				}
				if expr := leafExpr(col, op, f.Value); expr != nil {
					exprs = append(exprs, expr)
				}
			}
			if len(exprs) == 0 {
				continue
			}
			if g.Or {
				tx = tx.Where(clause.OrConditions{Exprs: exprs})
			} else {
				tx = tx.Where(clause.AndConditions{Exprs: exprs})
			}
		}

		// 口径限定：仅展示白名单内的用户类型（如剔除 robot），由服务层给定
		if q.Types != nil {
			tx = tx.Where(userAlias+".type IN ?", q.Types)
		}

		if q.ChannelCodes != nil {
			tx = tx.Where(userAlias+".channel_code IN ?", q.ChannelCodes)
		}
		return tx
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows := make([]dto.UserRow, 0, q.Limit)
	tx := base().Select(r.listSelect())
	if col, ok := queryColumns[q.SortField]; ok {
		tx = tx.Order(col + " " + sortOrder(q.SortDesc))
	}
	// 主键托底排序，避免排序值重复时分页结果不稳定
	tx = tx.Order(userAlias + ".id DESC").Limit(q.Limit).Offset((q.Page - 1) * q.Limit)
	if err := tx.Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// listJoins 业务扩展表与取回金额聚合子查询的左连接
// 业务扩展表主键即用户 ID，与用户表一对一；取回子查询按 user_id 分组后与用户同样最多一条，不影响行数与总数
func (r *UserRepository) listJoins() string {
	business := r.Quote(biz.UserBusiness{}.TableName())
	recovery := r.Quote(biz.GoodsRecovery{}.TableName())
	country := r.Quote(biz.CountryAll{}.TableName())
	statuses := make([]string, len(biz.GoodsRecoveryAmountStatuses))
	for i, s := range biz.GoodsRecoveryAmountStatuses {
		statuses[i] = strconv.Itoa(s)
	}
	return fmt.Sprintf(
		"LEFT JOIN %s AS %s ON %s.id = %s.id "+
			"LEFT JOIN (SELECT user_id, SUM(purchase_price) AS recovery_amount FROM %s WHERE status IN (%s) GROUP BY user_id) AS %s ON %s.user_id = %s.id "+
			"LEFT JOIN %s AS %s ON %s.id = %s.country_id",
		business, businessAlias, businessAlias, userAlias,
		recovery, strings.Join(statuses, ", "), recoveryAlias, recoveryAlias, userAlias,
		country, countryAlias, countryAlias, userAlias,
	)
}

// userColumns 用户主表直出列（以别名限定，无需兜底）
var userColumns = []string{"id", "nickname", "avatar", "type", "agent_id", "is_agent", "status", "channel_code", "join_time", "login_time"}

// businessColumns 业务扩展表列 → 输出别名；主播设置列一并查出供弹窗回显，免去额外的详情请求
var businessColumns = []struct {
	column string
	alias  string
}{
	{"total_recharge", "total_recharge"},
	{"amount", "balance"},
	{"base_box_power", "base_box_power"},
	{"box_play_level", "box_play_level"},
	{"box_play_level2", "box_play_level2"},
	{"box_play_level3", "box_play_level3"},
	{"battle_power", "battle_power"},
	{"battle_level", "battle_level"},
	{"battle_level2", "battle_level2"},
	{"battle_level3", "battle_level3"},
	{"box_bottom_power", "box_bottom_power"},
	{"battle_bottom_power", "battle_bottom_power"},
	{"amount_level", "amount_level"},
	{"roll_power", "roll_power"},
	{"recovery_power", "recovery_power"},
}

// listSelect 用户列表联查列，来自业务扩展表的数值列以 0 兜底（左连接可能缺行）
// COALESCE 为 MySQL / PostgreSQL 通用函数，不使用方言特有语法
// 关联表已被命名为别名，选择列只能引用别名（引用原表名会报 Unknown column）
func (r *UserRepository) listSelect() string {
	parts := make([]string, 0, len(userColumns)+len(businessColumns))
	for _, col := range userColumns {
		parts = append(parts, userAlias+"."+col)
	}
	for _, col := range businessColumns {
		parts = append(parts, fmt.Sprintf("COALESCE(%s.%s, 0) AS %s", businessAlias, col.column, col.alias))
	}
	// 取回金额 = 取回订单（status ∈ GoodsRecoveryAmountStatuses）聚合金额，以 0 兜底
	parts = append(parts, fmt.Sprintf(
		"COALESCE(%s.recovery_amount, 0) AS recovery_total",
		recoveryAlias,
	))
	// 国家名称：按 aa_user.country_id 关联 aa_country_all，取中文名；无国家（country_id=0 或无匹配）时为空
	parts = append(parts, fmt.Sprintf("COALESCE(%s.name_zh, '') AS country", countryAlias))
	return strings.Join(parts, ", ")
}

// Quote 按当前数据库方言包裹标识符（MySQL 反引号、PostgreSQL 双引号）
func (r *UserRepository) Quote(name string) string {
	var b strings.Builder
	r.DB().Dialector.QuoteTo(&b, name)
	return b.String()
}

// normalizeLike MySQL 等方言不支持 ILIKE，按当前方言收敛为 LIKE
// MySQL 默认排序规则本身大小写不敏感，语义等价；PostgreSQL 保持原生 ILIKE
func normalizeLike(op, dialect string) string {
	if strings.EqualFold(dialect, "postgres") || strings.EqualFold(dialect, "postgresql") {
		return op
	}
	switch op {
	case "ILIKE":
		return "LIKE"
	case "NOT ILIKE":
		return "NOT LIKE"
	}
	return op
}

// sortOrder 返回排序方向 SQL 关键字
func sortOrder(desc bool) string {
	if desc {
		return "DESC"
	}
	return "ASC"
}

// leafExpr 生成叶子条件表达式，操作符由服务层按白名单解析后传入
func leafExpr(column, op string, value any) clause.Expression {
	switch op {
	case "IS NULL", "IS NOT NULL":
		return gorm.Expr(column + " " + op)
	case "BETWEEN", "NOT BETWEEN":
		str, ok := value.(string)
		if !ok {
			return nil
		}
		parts := strings.SplitN(str, ",", 2)
		if len(parts) != 2 {
			return nil
		}
		return gorm.Expr(column+" "+op+" ? AND ?", strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]))
	case "LIKE", "NOT LIKE", "ILIKE", "NOT ILIKE":
		v := value
		if str, ok := v.(string); ok && !strings.Contains(str, "%") {
			v = "%" + str + "%"
		}
		return gorm.Expr(column+" "+op+" ?", v)
	case "IN", "NOT IN":
		return gorm.Expr(column+" "+op+" (?)", value)
	default:
		return gorm.Expr(column+" "+op+" ?", value)
	}
}

// UserBusinessLogRepository 业务库用户资金明细仓储
type UserBusinessLogRepository struct {
	*repository.Repository[biz.UserBusinessLog]
}

// NewUserBusinessLogRepository 创建资金明细仓储实例
func NewUserBusinessLogRepository() *UserBusinessLogRepository {
	return &UserBusinessLogRepository{
		Repository: repository.NewRepository[biz.UserBusinessLog](
			repository.WithDB(database.ExtraDB(ExtraDBName)),
		),
	}
}
