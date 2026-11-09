package stats

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
)

// StatsOperationService 运营统计服务
type StatsOperationService struct {
	service.IService[model.StatsOperation]
	repo *repoStats.StatsOperationRepository
}

// NewStatsOperationService 创建运营统计服务实例
func NewStatsOperationService(repo *repoStats.StatsOperationRepository) *StatsOperationService {
	return &StatsOperationService{
		IService: service.NewService[model.StatsOperation](repo),
		repo:     repo,
	}
}

// StatsOperationDailyRow 运营统计按日合计行：跨业务员合计各项指标，每日一行
type StatsOperationDailyRow struct {
	Date   *time.Time `json:"date"`   // 统计日期
	Count  int64      `json:"count"`  // 新增人数合计
	Paid   int64      `json:"paid"`   // 新增付费合计
	Share  int64      `json:"share"`  // 新增裂变合计
	Active int64      `json:"active"` // 活跃人数合计
	Amount float64    `json:"amount"` // 充值金额合计
}

// dailyMetricColumns 按日合计的指标列，列名与合计行字段名一致
// count 是 MySQL 保留字，引用时必须经 Dialector 按方言包裹
var dailyMetricColumns = []string{"date", "count", "paid", "share", "active", "amount"}

// DailyAggregate 不区分业务员，把命中查询条件（含数据权限）的明细行按日分组求和
// 明细仍按「每业务员每日一行」入库，仅在查询时聚合：业务部门 / 业务员 / 日期等条件
// 与数据权限子查询均以 WHERE 下发在分组前，合计天然收窄为命中明细的按日汇总
func (s *StatsOperationService) DailyAggregate(ctx context.Context, opts service.Options) ([]StatsOperationDailyRow, error) {
	quote := s.quoteColFunc()
	sumCol := func(col string) string { return "COALESCE(SUM(" + quote(col) + "), 0)" }

	columns := make([]string, 0, len(dailyMetricColumns))
	columns = append(columns, quote("date"))
	for _, col := range dailyMetricColumns[1:] {
		columns = append(columns, sumCol(col)+" AS "+quote(col))
	}

	page, limit := opts.Page, opts.Limit
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 10
	}

	var rows []StatsOperationDailyRow
	err := s.repo.DB().WithContext(ctx).Model(new(model.StatsOperation)).
		Scopes(dailyStmtScopes(s.BuildWhereScopes(opts.Wheres))...).
		Select(strings.Join(columns, ", ")).
		Group(quote("date")).
		Order(dailyOrderSQL(quote, sumCol, opts.SortField, opts.SortOrder)).
		Limit(limit).Offset((page - 1) * limit).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// DailyCount 与 DailyAggregate 同一套查询条件下，按日分组后的天数，作为列表 total
func (s *StatsOperationService) DailyCount(ctx context.Context, opts service.Options) (int64, error) {
	var total int64
	err := s.repo.DB().WithContext(ctx).Model(new(model.StatsOperation)).
		Scopes(dailyStmtScopes(s.BuildWhereScopes(opts.Wheres))...).
		Select("COUNT(DISTINCT " + s.quoteColFunc()("date") + ")").
		Scan(&total).Error
	if err != nil {
		return 0, err
	}
	return total, nil
}

// quoteColFunc 返回按当前数据库方言引用标识符的函数（MySQL 反引号 / PostgreSQL 双引号）
func (s *StatsOperationService) quoteColFunc() func(string) string {
	d := s.repo.DB().Dialector
	return func(col string) string {
		var b strings.Builder
		d.QuoteTo(&b, col)
		return b.String()
	}
}

// dailyStmtScopes 将服务层的 statement scopes 转为传统 API 所需的 func(*gorm.DB) *gorm.DB
// 聚合查询需 Scan 到自定义结构体，走的是传统 API 链路（与推广统计 Summary 同样处理）
func dailyStmtScopes(scopes []func(*gorm.Statement)) []func(*gorm.DB) *gorm.DB {
	result := make([]func(*gorm.DB) *gorm.DB, 0, len(scopes))
	for _, scope := range scopes {
		sc := scope
		result = append(result, func(tx *gorm.DB) *gorm.DB {
			sc(tx.Statement)
			return tx
		})
	}
	return result
}

// dailyOrderSQL 用户排序命中日期或指标列时按其排序，否则（含非法字段）按日期倒序兜底
// 分组行不再有单一主键，通用主键托底排序在此不适用；日期作为分组键自身保证排序稳定
// 指标列不可只按别名排序：PostgreSQL 中别名与输入列同名时 ORDER BY 仍优先解析为输入列，
// 会撞「必须出现在 GROUP BY 中」报错，故选与聚合表达式同源的写法，MySQL 下同样成立
func dailyOrderSQL(quote, sumCol func(string) string, sortField, sortOrder string) string {
	field := strings.TrimSpace(sortField)
	order := " DESC"
	if strings.EqualFold(strings.TrimSpace(sortOrder), "asc") {
		order = " ASC"
	}
	if field == "date" || !slices.Contains(dailyMetricColumns, field) {
		return quote("date") + order
	}
	// 按指标排序时，合计值相同的日间仍需稳定序保证分页不重不漏，用分组键日期托底（与通用主键托底同义）
	return sumCol(field) + order + ", " + quote("date") + " DESC"
}
