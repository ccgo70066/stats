package stats

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoStats "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/stats"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
)

// 推广后台三报表（经营日报 / 用户统计 / 主播统计）共用口径：
// 直读业务库 aa_stat_user_daily 宽表，剔除主播条件与主后台 StatMetric 同源（见仓储层常量）。
// 业务员（渠道）归属经 channel_code 下推，级联筛选解析为编码集合并与数据权限取交集；
// 报表口径「包含无渠道用户」：编码过滤恒定附带 OR channel_code = ''，无归属数据不因筛选丢失

// CodesResolver 把渠道级联筛选（公司 / 业务部门 / 业务员 ID）解析为业务员编码集合的注入回调，
// 由 handler 层传入 promotion 服务实现，避免 service 层 stats ←→ promotion 的循环依赖
type CodesResolver func(ctx context.Context, companyIDs, promoterIDs, channelIDs []int64) (codes []string, filtered bool, err error)

// ReportFilter 报表查询过滤器（前端条件组 + 数据权限解析后的最终形态）
type ReportFilter struct {
	from      string   // stat_date 起始（含），空=不限
	to        string   // stat_date 截止（含），空=不限
	codes     []string // 可见∩筛选的业务员编码；nil=不受限
	userID    int64    // 用户 ID 精确检索
	nickname  string   // 昵称模糊检索
	userTypes []int64  // 用户统计类型筛选：1=用户 2=主播 3=代理（用户中的 is_agent）；空=默认剔主播
	sortField string
	sortOrder string
	page      int
	limit     int // 0=不分页（导出）
}

// BuildReportFilter 从通用查询选项解析报表过滤器：日期 / 检索 / 类型直取，
// 级联筛选经 resolve 解析为编码集合后与数据权限 permCodes 取交集。
// permCodes 取自 VisibleChannelCodes：nil=超管不受限，空切片=未绑定任何业务员（零可见，shortCircuited=true）
func BuildReportFilter(ctx context.Context, opts service.Options, permCodes []string, resolve CodesResolver) (f *ReportFilter, shortCircuited bool, err error) {
	f = &ReportFilter{
		sortField: strings.TrimSpace(opts.SortField),
		sortOrder: opts.SortOrder,
		page:      opts.Page,
		limit:     opts.Limit,
	}
	if f.page < 1 {
		f.page = 1
	}
	// limit 未传（=0）视为导出请求的不分页模式；列表请求由前端始终携带
	f.limit = opts.Limit
	if f.limit < 0 {
		f.limit = 30
	}

	var companyIDs, promoterIDs, channelIDs []int64
	for _, g := range opts.Wheres {
		for _, w := range g.Wheres {
			switch w.Field {
			case "date":
				dates := dateRangeOf(w)
				if dates[0] != "" {
					f.from, f.to = dates[0], dates[1]
				}
			case "company_id":
				companyIDs = append(companyIDs, valueToAnyIDs(w.Value)...)
			case "promoter_id":
				promoterIDs = append(promoterIDs, valueToAnyIDs(w.Value)...)
			case "channel_id":
				channelIDs = append(channelIDs, valueToAnyIDs(w.Value)...)
			case "user_id":
				if ids := valueToAnyIDs(w.Value); len(ids) > 0 {
					f.userID = ids[0]
				}
			case "nickname":
				f.nickname = strings.TrimSpace(valueToString(w.Value))
			case "user_type":
				f.userTypes = append(f.userTypes, valueToAnyIDs(w.Value)...)
			}
		}
	}
	if f.from == "" {
		now := time.Now()
		f.from = now.AddDate(0, 0, -29).Format("2006-01-02")
		f.to = now.Format("2006-01-02")
	}

	if permCodes != nil && len(permCodes) == 0 {
		return nil, true, nil
	}
	filterCodes, hasFilter, err := resolve(ctx, companyIDs, promoterIDs, channelIDs)
	if err != nil {
		return nil, false, err
	}
	f.codes = intersectCodes(permCodes, filterCodes, hasFilter)
	if f.codes != nil && len(f.codes) == 0 {
		return nil, true, nil
	}
	return f, false, nil
}

// Paging 返回分页参数（limit=0 表示不分页），供 handler 层截页使用
func (f *ReportFilter) Paging() (page, limit int) { return f.page, f.limit }

// intersectCodes 数据权限集合与级联筛选集合求交：
// 权限 nil 且无筛选 → nil（不受限）；权限 nil 且有筛选 → 筛选集合；
// 权限受限时筛选集合（如有）取交集，未筛选则用权限全集
func intersectCodes(perm, filtered []string, hasFilter bool) []string {
	if perm == nil {
		if hasFilter {
			return filtered
		}
		return nil
	}
	if !hasFilter {
		return perm
	}
	set := make(map[string]struct{}, len(perm))
	for _, c := range perm {
		set[c] = struct{}{}
	}
	out := make([]string, 0, len(filtered))
	for _, c := range filtered {
		if _, ok := set[c]; ok {
			out = append(out, c)
		}
	}
	return out
}

// dateRangeOf 提取 BETWEEN / eq 条件的日期串（截取到日，兼容带时间的取值）
// 前端日期范围以「start 00:00:00,end 23:59:59」逗号串下发，此处拆分起止两端
func dateRangeOf(w service.Where) [2]string {
	rv := reflect.ValueOf(w.Value)
	pick := func(v any) string {
		s := valueToString(v)
		if len(s) >= 10 {
			return s[:10]
		}
		return s
	}
	if rv.IsValid() && rv.Kind() == reflect.Slice {
		if rv.Len() >= 2 {
			return [2]string{pick(rv.Index(0).Interface()), pick(rv.Index(1).Interface())}
		}
		if rv.Len() == 1 {
			d := pick(rv.Index(0).Interface())
			return [2]string{d, d}
		}
		return [2]string{}
	}
	if s, ok := w.Value.(string); ok && strings.Contains(s, ",") {
		parts := strings.SplitN(s, ",", 2)
		return [2]string{pick(strings.TrimSpace(parts[0])), pick(strings.TrimSpace(parts[1]))}
	}
	if d := pick(w.Value); d != "" {
		return [2]string{d, d}
	}
	return [2]string{}
}

func valueToAnyIDs(value any) []int64 {
	var ids []int64
	appendOne := func(v any) {
		switch t := v.(type) {
		case int:
			ids = append(ids, int64(t))
		case int64:
			ids = append(ids, t)
		case uint:
			ids = append(ids, int64(t))
		case float64:
			ids = append(ids, int64(t))
		case string:
			if n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64); err == nil {
				ids = append(ids, n)
			}
		}
	}
	rv := reflect.ValueOf(value)
	if rv.IsValid() && rv.Kind() == reflect.Slice {
		for i := 0; i < rv.Len(); i++ {
			appendOne(rv.Index(i).Interface())
		}
	} else {
		appendOne(value)
	}
	return ids
}

func valueToString(value any) string {
	switch t := value.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

// condWriter 拼装 WHERE 片段与参数
type condWriter struct {
	conds []string
	args  []any
}

func (w *condWriter) add(cond string, args ...any) {
	w.conds = append(w.conds, cond)
	w.args = append(w.args, args...)
}

// applyBase 三报表共有的基础条件：宽表别名 d、aa_user 别名 u、日期区间、排除机器人、渠道编码（含无渠道）
func (f *ReportFilter) applyBase(w *condWriter) {
	w.add("d.`stat_date` BETWEEN ? AND ?", f.from, f.to)
	w.add(repoStats.BotCond)
	if f.codes != nil {
		w.add("(d.`channel_code` IN ? OR d.`channel_code` = '')", f.codes)
	}
}

// statJoin 宽表查询统一的 aa_user 关联（剔除主播条件依赖 u.type / u.anchor_time）
var statJoin = "LEFT JOIN `" + biz.User{}.TableName() + "` u ON u.`id` = d.`user_id`"

// statDailyTable 业务库统计宽表全名
var statDailyTable = biz.StatUserDaily{}.TableName()

// round2 / round2p / rateP 报表数值处理：金额两位小数；比率为合并计算，分母为 0 返回 null
func round2(v float64) float64 {
	return float64(int64(v*100+signHalf(v))) / 100
}

func round2p(v *float64) *float64 {
	if v == nil {
		return nil
	}
	r := round2(*v)
	return &r
}

func signHalf(v float64) float64 {
	if v < 0 {
		return -0.5
	}
	return 0.5
}

func rateP(numerator, denominator int64) *float64 {
	if denominator <= 0 {
		return nil
	}
	r := round2(float64(numerator) * 100 / float64(denominator))
	return &r
}

// userMini 下级树展开所需的最小用户信息
type userMini struct {
	ID       int64     `gorm:"column:id"`
	ParentID int64     `gorm:"column:parent_id"`
	JoinTime time.Time `gorm:"column:join_time"`
}

// loadUserTree 全量加载剔除机器人的用户 (id, parent_id, join_time) 构建父子邻接表（与主后台主播统计同口径）
func (s *StatReportShared) loadUserTree(ctx context.Context) (map[int64][]userMini, error) {
	var rows []userMini
	err := s.repo.DB().WithContext(ctx).Model(new(biz.User)).
		Select("id", "parent_id", "join_time").
		Where("type NOT IN (?)", []int{biz.UserTypeRobot, biz.UserTypeBattleRobot}).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("load user tree: %w", err)
	}
	children := make(map[int64][]userMini, len(rows))
	for _, r := range rows {
		if r.ParentID > 0 {
			children[r.ParentID] = append(children[r.ParentID], r)
		}
	}
	return children, nil
}

// subtreeCounts 主播下级树计数：区间新增（直接/间接）与累计总数（直接/间接）。
// parent_id 存在自引用脏数据，visited 防止环导致死循环；口径与主后台 Anchor::subtreeStats 一致
func subtreeCounts(children map[int64][]userMini, anchorID int64, from, to string) (directNew, indirectNew, direct, indirect int) {
	inRange := func(t time.Time) bool {
		d := t.Format("2006-01-02")
		return d >= from && d <= to
	}
	visited := map[int64]struct{}{anchorID: {}}
	level := children[anchorID]
	for _, u := range level {
		if _, ok := visited[u.ID]; ok {
			continue
		}
		visited[u.ID] = struct{}{}
		direct++
		if inRange(u.JoinTime) {
			directNew++
		}
	}
	for len(level) > 0 {
		var next []userMini
		for _, u := range level {
			for _, c := range children[u.ID] {
				if _, ok := visited[c.ID]; ok {
					continue
				}
				visited[c.ID] = struct{}{}
				indirect++
				if inRange(c.JoinTime) {
					indirectNew++
				}
				next = append(next, c)
			}
		}
		level = next
	}
	return
}

// StatReportShared 三报表服务共用的仓储句柄
type StatReportShared struct {
	repo *repoStats.StatReportRepository
}

func newStatReportShared(repo *repoStats.StatReportRepository) StatReportShared {
	return StatReportShared{repo: repo}
}

// db 暴露业务库句柄给导出与兜底查询
func (s *StatReportShared) db() *gorm.DB {
	return s.repo.DB()
}
