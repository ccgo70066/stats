package promotion

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 促销码联查表别名：pc = aa_payx_promocode，u = aa_user
const (
	promocodeAlias = "pc"
	promocodeUser  = "u"
)

// promocodeColumns 对外字段名 → 联查列，未收录的字段将被静默忽略（字段名不直接拼 SQL，防注入）
var promocodeColumns = map[string]string{
	"id":           promocodeAlias + ".id",
	"user_id":      promocodeAlias + ".user_id",
	"code":         promocodeAlias + ".code",
	"type":         promocodeAlias + ".type",
	"value":        promocodeAlias + ".value",
	"use_count":    promocodeAlias + ".use_count",
	"total_amount": promocodeAlias + ".total_amount",
	"status":       promocodeAlias + ".status",
	"create_time":  promocodeAlias + ".create_time",
	"nickname":     promocodeUser + ".nickname",
	"channel_code": promocodeUser + ".channel_code",
}

// promocodeFuzzyIntColumns 允许按片段模糊匹配的整型列：命中这些列的 LIKE 条件先按方言转为文本再比较
var promocodeFuzzyIntColumns = map[string]struct{}{"user_id": {}}

// PromocodeFilter 一条列表过滤条件，Operator 必须是已完成别名解析的 SQL 操作符
type PromocodeFilter struct {
	Field    string
	Operator string
	Value    any
}

// PromocodeFilterGroup 过滤条件组，组内按 Or 决定 AND / OR 连接，组间恒定 AND
type PromocodeFilterGroup struct {
	Filters []PromocodeFilter
	Or      bool
}

// PromocodeQuery 促销码列表联查参数
type PromocodeQuery struct {
	Groups []PromocodeFilterGroup
	// ChannelCodes 业务员编码白名单（数据权限），非 nil 时追加用户业务员的 IN 过滤
	// nil 表示不限制（超管），空切片表示无任何可见业务员
	ChannelCodes []string
	SortField    string
	SortDesc     bool
	Page         int
	Limit        int
}

// PromocodeRepository 业务库促销码仓储
// 数据位于外部业务库（aa_payx_promocode），所属用户与业务员编码联查 aa_user，
// 数据权限口径与用户列表一致（按用户业务员编码限定）
type PromocodeRepository struct {
	*repository.Repository[biz.PayxPromocode]
}

// NewPromocodeRepository 创建促销码仓储实例（数据库实例为 database.extra 中的 mysql_one）
func NewPromocodeRepository() *PromocodeRepository {
	return &PromocodeRepository{
		Repository: repository.NewRepository[biz.PayxPromocode](
			repository.WithDB(database.ExtraDB(repoUser.ExtraDBName)),
		),
	}
}

// ListRows 联查促销码列表并返回行数据与总数
// 泛型 API 的 Joins 仅支持 Schema 关联，此处查询目标是跨表结果集（dto.PromocodeRow），故使用传统 API 拼装
func (r *PromocodeRepository) ListRows(ctx context.Context, q PromocodeQuery) ([]dto.PromocodeRow, int64, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Limit < 1 {
		q.Limit = 10
	}

	base := func() *gorm.DB {
		tx := r.DB().WithContext(ctx).
			Table(r.Quote(biz.PayxPromocode{}.TableName()) + " AS " + promocodeAlias).
			Joins(r.listJoins())

		for _, g := range q.Groups {
			exprs := make([]clause.Expression, 0, len(g.Filters))
			for _, f := range g.Filters {
				col, ok := promocodeColumns[f.Field]
				if !ok {
					continue
				}
				op := normalizeLike(f.Operator, r.DB().Dialector.Name())
				// 整型列（如所属用户 ID）参与模糊匹配时先按方言转为文本，避免整型与模式串直接比较
				if _, isInt := promocodeFuzzyIntColumns[f.Field]; isInt && repository.IsLikeOp(op) {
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

		// 数据权限：按联查用户的业务员编码限定可见范围
		if q.ChannelCodes != nil {
			tx = tx.Where(promocodeUser+".channel_code IN ?", q.ChannelCodes)
		}
		return tx
	}

	var total int64
	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	rows := make([]dto.PromocodeRow, 0, q.Limit)
	tx := base().Select(r.listSelect())
	if col, ok := promocodeColumns[q.SortField]; ok {
		tx = tx.Order(col + " " + promocodeSortOrder(q.SortDesc))
	}
	// 主键托底排序，避免排序值重复时分页结果不稳定
	tx = tx.Order(promocodeAlias + ".id DESC").Limit(q.Limit).Offset((q.Page - 1) * q.Limit)
	if err := tx.Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// MaxRatioLimit 取业务库 aa_config 中 promocode_max_limit 的值作为比例类型的封顶值
// 配置缺失或不可解析为数值时返回 (0, false)，由服务层决定放行或拒绝
func (r *PromocodeRepository) MaxRatioLimit(ctx context.Context) (float64, bool, error) {
	cfg, err := gorm.G[biz.ConfigItem](r.DB().WithContext(ctx)).
		Where("name = ?", biz.PromocodeMaxLimitConfigName).First(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(cfg.Value), 64)
	if err != nil {
		return 0, false, nil
	}
	return v, true, nil
}

// UserChannelCode 取指定业务库用户的业务员编码，用户不存在时返回 found=false
func (r *PromocodeRepository) UserChannelCode(ctx context.Context, userID int) (string, bool, error) {
	u, err := gorm.G[biz.User](r.DB().WithContext(ctx)).Where("id = ?", userID).First(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return u.ChannelCode, true, nil
}

// UserIDsByPks 取指定促销码主键集合对应的所属用户 ID（去重），供删除前的数据权限校验
func (r *PromocodeRepository) UserIDsByPks(ctx context.Context, pks []string) ([]int, error) {
	if len(pks) == 0 {
		return nil, nil
	}
	var ids []int
	if err := r.DB().WithContext(ctx).Model(new(biz.PayxPromocode)).
		Where("id IN ?", pks).Distinct().Pluck("user_id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

// UsedCountByPks 统计指定主键集合中已有使用次数（use_count > 0）的促销码条数，供删除前拦截
func (r *PromocodeRepository) UsedCountByPks(ctx context.Context, pks []string) (int64, error) {
	if len(pks) == 0 {
		return 0, nil
	}
	var n int64
	if err := r.DB().WithContext(ctx).Model(new(biz.PayxPromocode)).
		Where("id IN ?", pks).Where("use_count > 0").Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// listJoins 所属用户左连接（促销码 user_id 指向 aa_user.id）
// 关联表已被命名为别名，连接条件只能引用别名
func (r *PromocodeRepository) listJoins() string {
	user := r.Quote(biz.User{}.TableName())
	return fmt.Sprintf("LEFT JOIN %s AS %s ON %s.id = %s.user_id",
		user, promocodeUser, promocodeUser, promocodeAlias)
}

// listSelect 促销码联查列，所属用户昵称 / 业务员编码以空串兜底（左连接可能缺行）
// 关联表已被命名为别名，选择列只能引用别名（引用原表名会报 Unknown column）
func (r *PromocodeRepository) listSelect() string {
	parts := []string{
		promocodeAlias + ".id",
		promocodeAlias + ".user_id",
		promocodeAlias + ".code",
		promocodeAlias + ".type",
		promocodeAlias + ".value",
		"COALESCE(" + promocodeAlias + ".use_count, 0) AS use_count",
		"COALESCE(" + promocodeAlias + ".total_amount, 0) AS total_amount",
		promocodeAlias + ".status",
		promocodeAlias + ".create_time",
		"COALESCE(" + promocodeUser + ".nickname, '') AS nickname",
		"COALESCE(" + promocodeUser + ".channel_code, '') AS channel_code",
	}
	return strings.Join(parts, ", ")
}

// Quote 按当前数据库方言包裹标识符（MySQL 反引号、PostgreSQL 双引号）
func (r *PromocodeRepository) Quote(name string) string {
	var b strings.Builder
	r.DB().Dialector.QuoteTo(&b, name)
	return b.String()
}

// normalizeLike MySQL 等方言不支持 ILIKE，按当前方言收敛为 LIKE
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

// promocodeSortOrder 返回排序方向 SQL 关键字
func promocodeSortOrder(desc bool) string {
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
