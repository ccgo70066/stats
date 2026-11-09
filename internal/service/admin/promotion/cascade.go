package promotion

import (
	"context"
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
