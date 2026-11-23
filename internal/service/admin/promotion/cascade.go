package promotion

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
)

// 本文件提供「业务部门筛选展开为自身与全部下级」的共用口径：
// 业务部门树以 promotion_promoter.pid 表达上下级（部门 → 业务部门），
// 业务员挂在叶子业务部门名下，因此按业务部门（含部门节点）筛选时须先沿树下钻展开 ID 集合，
// 选中部门才能命中其名下全部业务部门的业务员 / 明细，口径与数据权限（visiblePromoterIDs）完全一致

// ExpandPromoterWheres 将查询条件组中 field 字段（值为业务部门 ID，单选标量或多选集合均可）的条件展开为「自身与全部下级」，
// 其余字段的条件原样返回；返回全新的条件组副本，不修改入参
// 展开后值变为集合，运算符统一改为 IN（eq + 集合值会生成非法 SQL）
// 供业务员列表（field=promoter_id）与统计列表（field=promotion_channel.promoter_id）等读路径使用；
// 调用时序须在数据权限条件追加之前：权限集合按账号绑定直取（公司账号非子树闭包），不应被再次下钻展开
func ExpandPromoterWheres(ctx context.Context, field string, groups []service.WhereGroup) ([]service.WhereGroup, error) {
	e := &promoterExpander{}
	out := make([]service.WhereGroup, 0, len(groups))
	for _, g := range groups {
		ng := g
		ng.Wheres = append([]service.Where(nil), g.Wheres...)
		for i, w := range ng.Wheres {
			if w.Field != field {
				continue
			}
			ids := valueToIDs(w.Value)
			if len(ids) == 0 {
				continue
			}
			expanded, err := e.expand(ctx, ids)
			if err != nil {
				return nil, err
			}
			w.Value = expanded
			// 展开后值为集合，运算符统一转 IN（兼容前端单选 eq 提交）
			w.Operator = "IN"
			ng.Wheres[i] = w
		}
		out = append(out, ng)
	}
	return out, nil
}

// ExpandAgentCascadeWheres 推广代理列表：代理归属（公司 / 业务部门）仅通过 code 关联到业务员，
// 代理表自身的 company_id / promoter_id 列恒为 0，直接按其筛选必然查不到数据，
// 故把二者改写为「code IN (符合公司 / 部门条件的业务员编码集合)」，派生条件挂代理本表 code 列
func ExpandAgentCascadeWheres(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
	return expandCascadeWheres(ctx, groups, "company_id", "promoter_id", "code")
}

// ExpandStatsAgentCascadeWheres 代理统计列表：级联筛选字段为关联字段 promotion_agent.*，同样受代理
// company_id / promoter_id 恒为 0 的影响，改写为「agent_id IN (归属该公司的统计行)」：
// 统计行以 agent_id 关联代理主键，沿 promotion_agent.code → promotion_channel 链取归属代理主键集合
func ExpandStatsAgentCascadeWheres(ctx context.Context, groups []service.WhereGroup) ([]service.WhereGroup, error) {
	return expandCascadeWheres(ctx, groups, "promotion_agent.company_id", "promotion_agent.promoter_id", "agent_id")
}

// expandCascadeWheres 级联改写共用实现：把公司 / 业务部门条件（字段名由调用方指定）改写为
// 「codeField IN (符合公司 / 部门条件的业务员编码集合)」：业务部门条件先沿 pid 树下钻展开为自身与全部下级
// （与数据权限口径一致），再据此查询 promotion_channel 取编码集合；原公司 / 部门条件从结果中剔除，
// 业务员(编码)精确筛选保持不动，派生条件单独成组与其它条件按组间 AND 组合。
// 未选择公司且未选择业务部门时条件组原样返回；返回全新的条件组副本，不修改入参，调用时序须在数据权限条件追加之前
func expandCascadeWheres(ctx context.Context, groups []service.WhereGroup, companyField, promoterField, codeField string) ([]service.WhereGroup, error) {
	var companyIDs, promoterIDs []int64
	var hasCompany, hasPromoter bool // 标记是否选中对应层级，据此决定是否追加该过滤
	for _, g := range groups {
		for _, w := range g.Wheres {
			switch w.Field {
			case companyField:
				if ids := valueToIDs(w.Value); len(ids) > 0 {
					hasCompany = true
					companyIDs = append(companyIDs, ids...)
				}
			case promoterField:
				if ids := valueToIDs(w.Value); len(ids) > 0 {
					hasPromoter = true
					promoterIDs = append(promoterIDs, ids...)
				}
			}
		}
	}
	if !hasCompany && !hasPromoter {
		return groups, nil
	}

	if hasPromoter {
		e := &promoterExpander{}
		expanded, err := e.expand(ctx, promoterIDs)
		if err != nil {
			return nil, fmt.Errorf("expand channel children: %w", err)
		}
		promoterIDs = expanded
	}

	// 拼接公司 / 业务部门归属条件（二者至少选中其一，前置已早退），单次链式查询取编码
	conds := make([]string, 0, 2)
	args := make([]any, 0, 2)
	if hasCompany {
		conds = append(conds, "company_id IN ?")
		args = append(args, companyIDs)
	}
	if hasPromoter {
		conds = append(conds, "promoter_id IN ?")
		args = append(args, promoterIDs)
	}
	channels, err := gorm.G[model.PromotionChannel](database.DB().WithContext(ctx)).
		Select("code").Where(strings.Join(conds, " AND "), args...).Find(ctx)
	if err != nil {
		return nil, fmt.Errorf("query owning promoter code: %w", err)
	}
	codes := channelCodesOf(channels)

	// 派生条件目标字段为主键（统计行 agent_id）时，沿编码回查归属代理主键集合（泛型无 Pluck，查行后取 ID）
	value := any(codes)
	if codeField == "agent_id" {
		agents, err := gorm.G[model.PromotionAgent](database.DB().WithContext(ctx)).
			Select("id").Where("code IN ?", codes).Find(ctx)
		if err != nil {
			return nil, fmt.Errorf("query owning agent ID: %w", err)
		}
		agentIDs := make([]uint, 0, len(agents))
		for _, a := range agents {
			agentIDs = append(agentIDs, a.ID)
		}
		value = agentIDs
	}

	// 剔除公司 / 业务部门条件，保留其余条件；空组丢弃
	out := make([]service.WhereGroup, 0, len(groups))
	for _, g := range groups {
		kept := make([]service.Where, 0, len(g.Wheres))
		for _, w := range g.Wheres {
			if w.Field == companyField || w.Field == promoterField {
				continue
			}
			kept = append(kept, w)
		}
		if len(kept) == 0 {
			continue
		}
		ng := g
		ng.Wheres = kept
		out = append(out, ng)
	}

	// 派生条件单独成组，与其余条件按组间 AND 组合（集合为空时该组自然过滤出零行，即该公司 / 部门下无归属数据）
	out = append(out, service.WhereGroup{Wheres: []service.Where{{Field: codeField, Operator: "IN", Value: value}}})
	return out, nil
}

// promoterExpander 单次请求内的业务部门子树展开器：多条业务部门筛选条件共用一份业务部门全量列表
type promoterExpander struct {
	all    []model.PromotionPromoter
	loaded bool
}

func (e *promoterExpander) expand(ctx context.Context, ids []int64) ([]int64, error) {
	if !e.loaded {
		var err error
		e.all, err = gorm.G[model.PromotionPromoter](database.DB().WithContext(ctx)).Find(ctx)
		if err != nil {
			return nil, err
		}
		e.loaded = true
	}
	subtree := descendantIDs(e.all, ids)
	// descendantIDs 返回 []uint，统一转回 int64 与筛选链路的 ID 类型保持一致
	expanded := make([]int64, 0, len(subtree))
	for _, id := range subtree {
		expanded = append(expanded, int64(id))
	}
	return expanded, nil
}

// valueToIDs 将筛选值统一转换为 int64 ID 列表，兼容三种来源：
// JSON 绑定出的 []any（元素为 float64 / string）、程序内构造的 typed slice（如 []uint）、单值
// 无法解析的元素直接忽略
func valueToIDs(value any) []int64 {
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

	// typed slice 种类不定（[]uint / []int64 / []any 等），用反射统一遍历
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
