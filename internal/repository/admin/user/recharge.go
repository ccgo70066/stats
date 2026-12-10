package user

import (
	"context"
	"fmt"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 充值记录联查表别名
const (
	orderAlias     = "o"
	orderUserAlias = "u"
	parentAlias    = "p"
)

// rechargeColumns 对外字段名 → 联查列，未收录的字段将被静默忽略（字段名不直接拼 SQL，防注入）
var rechargeColumns = map[string]string{
	"id":            orderAlias + ".id",
	"order_no":      orderAlias + ".order_no",
	"trade_no":      orderAlias + ".trade_no",
	"user_id":       orderAlias + ".user_id",
	"user_type":     orderUserAlias + ".type",
	"nickname":      orderUserAlias + ".nickname",
	"is_agent":      orderUserAlias + ".is_agent",
	"channel_code":  orderUserAlias + ".channel_code",
	"amount":        orderAlias + ".amount",
	"pay_amount":    orderAlias + ".pay_amount",
	"extra_amount":  orderAlias + ".extra_amount",
	"status":        orderAlias + ".status",
	"created_at":    orderAlias + ".created_at",
	"paid_at":       orderAlias + ".paid_at",
	"is_reorder":    orderAlias + ".is_reorder",
	"reorder_at":    orderAlias + ".reorder_at",
	"currency_code": orderAlias + ".currency_code",
}

// rechargeFuzzyIntColumns 允许按片段模糊匹配的整型列：命中这些列的 LIKE 条件先按方言转为文本再比较
var rechargeFuzzyIntColumns = map[string]struct{}{"user_id": {}}

// rechargeSortColumns 可排序列，未收录的排序请求回落到默认排序
var rechargeSortColumns = map[string]string{
	"id":           orderAlias + ".id",
	"user_id":      orderAlias + ".user_id",
	"amount":       orderAlias + ".amount",
	"pay_amount":   orderAlias + ".pay_amount",
	"created_at":   orderAlias + ".created_at",
	"paid_at":      orderAlias + ".paid_at",
	"status":       orderAlias + ".status",
	"order_no":     orderAlias + ".order_no",
	"channel_code": orderUserAlias + ".channel_code",
}

// RechargeQuery 充值记录联查参数
type RechargeQuery struct {
	// Groups 业务过滤条件组，组内按 Or 决定 AND / OR 连接，组间恒定 AND
	Groups []FilterGroup
	// Statuses 订单状态白名单（本模块固定为支付成功），非 nil 时追加 status IN 过滤
	Statuses []int
	// ChannelCodes 业务员编码白名单，非 nil 时追加用户业务员的 IN 过滤
	// nil 表示不限制（超管），空切片表示无任何可见业务员
	ChannelCodes []string
	// AgentIDs 代理记录 ID 白名单（aa_user.agent_id），非 nil 时追加用户所属代理的 IN 过滤
	AgentIDs []int64
	// Types 下单用户的类型白名单（如仅普通用户），非 nil 时追加用户类型的 IN 过滤
	Types     []int
	SortField string
	SortDesc  bool
	Page      int
	Limit     int
}

// RechargeRepository 业务库充值记录仓储
type RechargeRepository struct {
	*repository.Repository[biz.PayxOrder]
}

// NewRechargeRepository 创建充值记录仓储实例（数据库实例为 database.extra 中的 mysql_one）
func NewRechargeRepository() *RechargeRepository {
	return &RechargeRepository{
		Repository: repository.NewRepository[biz.PayxOrder](
			repository.WithDB(database.ExtraDB(ExtraDBName)),
		),
	}
}

// ListRows 联查充值记录列表并返回行数据与总数
// 泛型 API 的 Joins 仅支持 Schema 关联，此处查询目标是跨表结果集（dto.UserRechargeRow），故使用传统 API 拼装
// 方法名避开基类的 List，以免破坏 IRepository 的接口实现
func (r *RechargeRepository) ListRows(ctx context.Context, q RechargeQuery) ([]dto.UserRechargeRow, int64, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Limit < 1 {
		q.Limit = 10
	}

	var total int64
	if err := r.applyListConditions(ctx, q).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows := make([]dto.UserRechargeRow, 0, q.Limit)
	tx := r.applyListConditions(ctx, q).Select(r.listSelect())
	if col, ok := rechargeSortColumns[q.SortField]; ok {
		tx = tx.Order(col + " " + sortOrder(q.SortDesc))
	}
	// 主键托底排序，避免排序值重复时分页结果不稳定
	tx = tx.Order(orderAlias + ".id DESC").Limit(q.Limit).Offset((q.Page - 1) * q.Limit)
	if err := tx.Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// applyListConditions 组装充值联查的表、连接与全部过滤条件（不含 Select / 排序 / 分页），
// 供列表与合计共用，确保合计金额与列表命中同一批记录
func (r *RechargeRepository) applyListConditions(ctx context.Context, q RechargeQuery) *gorm.DB {
	tx := r.DB().WithContext(ctx).
		Table(r.Quote(biz.PayxOrder{}.TableName()) + " AS " + orderAlias).
		Joins(r.listJoins())

	// 对账口径：仅统计指定状态的订单，状态由服务层给定，不接受前端覆盖
	if q.Statuses != nil {
		tx = tx.Where(orderAlias+".status IN ?", q.Statuses)
	}

	for _, g := range q.Groups {
		exprs := make([]clause.Expression, 0, len(g.Filters))
		for _, f := range g.Filters {
			col, ok := rechargeColumns[f.Field]
			if !ok {
				continue
			}
			op := normalizeLike(f.Operator, r.DB().Dialector.Name())
			// 整型列（如下单用户 ID）参与模糊匹配时先按方言转为文本，避免整型与模式串直接比较
			if _, isInt := rechargeFuzzyIntColumns[f.Field]; isInt && repository.IsLikeOp(op) {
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

	if q.ChannelCodes != nil {
		tx = tx.Where(orderUserAlias+".channel_code IN ?", q.ChannelCodes)
	}
	if q.AgentIDs != nil {
		tx = tx.Where(orderUserAlias+".agent_id IN ?", q.AgentIDs)
	}
	if q.Types != nil {
		tx = tx.Where(orderUserAlias+".type IN ?", q.Types)
	}
	return tx
}

// SumAmount 按与列表相同的过滤条件对充值金额（amount）求和，供跨分页的合计展示
func (r *RechargeRepository) SumAmount(ctx context.Context, q RechargeQuery) (float64, error) {
	var sum float64
	err := r.applyListConditions(ctx, q).
		Select("COALESCE(SUM(" + orderAlias + ".amount), 0)").
		Scan(&sum).Error
	if err != nil {
		return 0, err
	}
	return sum, nil
}

// Quote 按当前数据库方言包裹标识符（MySQL 反引号、PostgreSQL 双引号）
func (r *RechargeRepository) Quote(name string) string {
	var b strings.Builder
	r.DB().Dialector.QuoteTo(&b, name)
	return b.String()
}

// listJoins 下单用户与上级用户的左连接
// 上级用户由 aa_user.parent_id 指向，无上级（parent_id = 0）时连接不到行，展示为空
// 连接条件同样只能引用已命名的别名
func (r *RechargeRepository) listJoins() string {
	user := r.Quote(biz.User{}.TableName())
	return fmt.Sprintf(
		"LEFT JOIN %s AS %s ON %s.id = %s.user_id "+
			"LEFT JOIN %s AS %s ON %s.id = %s.parent_id",
		user, orderUserAlias, orderUserAlias, orderAlias,
		user, parentAlias, parentAlias, orderUserAlias,
	)
}

// listSelect 充值记录联查列
// 关联表已被命名为别名，选择列只能引用别名（引用原表名会报 Unknown column）
// 金额列以 0 兜底（左连接可能缺行，也避免 NULL 扫描进非指针字段）
func (r *RechargeRepository) listSelect() string {
	parts := []string{
		orderAlias + ".id",
		orderAlias + ".order_no",
		orderAlias + ".trade_no",
		orderAlias + ".user_id",
		// 下单用户类型取自联查的用户表，缺行时以 0 兜底（避免 NULL 扫描进非指针字段）
		"COALESCE(" + orderUserAlias + ".type, 0) AS user_type",
		"COALESCE(" + orderUserAlias + ".nickname, '') AS nickname",
		"COALESCE(" + parentAlias + ".id, 0) AS parent_user_id",
		"COALESCE(" + parentAlias + ".nickname, '') AS parent_nick",
		// 下单用户是否代理（aa_user.is_agent，1=代理），供服务层判定代理用户染色与筛选同口径
		"COALESCE(" + orderUserAlias + ".is_agent, 0) AS is_agent",
		"COALESCE(" + orderUserAlias + ".channel_code, '') AS channel_code",
		"COALESCE(" + orderAlias + ".amount, 0) AS amount",
		"COALESCE(" + orderAlias + ".extra_amount, 0) AS extra_amount",
		"COALESCE(" + orderAlias + ".pay_amount, 0) AS pay_amount",
		"COALESCE(" + orderAlias + ".currency_code, '') AS currency_code",
		orderAlias + ".status",
		orderAlias + ".created_at",
		orderAlias + ".paid_at",
		"COALESCE(" + orderAlias + ".is_reorder, 0) AS is_reorder",
		orderAlias + ".reorder_at",
		// 操作人主库管理员 ID（仅后台充值订单写入），供服务层跨库回填昵称；缺行以 0 兑底
		"COALESCE(" + orderAlias + ".reorder_admin, 0) AS reorder_admin",
	}
	return strings.Join(parts, ", ")
}
