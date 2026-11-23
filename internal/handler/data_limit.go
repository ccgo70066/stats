package handler

import (
	"reflect"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/kit/httpx"
	"github.com/ai-go-hub/ai-go-admin/internal/middleware"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	"github.com/ai-go-hub/ai-go-admin/pkg/structx"

	"github.com/gin-gonic/gin"
)

// applyDataLimitFilter 依据数据限制配置为查询选项追加过滤条件
// personal：限制字段 = 当前管理员 ID；auth：限制字段 IN (可见管理员 ID 集)
// 关闭模式或未登录时不改动 opts；auth 模式下超管不受限（GetDataLimitAdminIDs 返回 nil）
func (h *Handler[T]) applyDataLimitFilter(c *gin.Context, opts *service.Options) error {
	cfg := h.cfg.DataLimit
	if cfg.Mode == DataLimitOff {
		return nil
	}

	admin := middleware.GetAdmin(c)
	if admin == nil {
		return nil
	}

	switch cfg.Mode {
	case DataLimitPersonal:
		opts.Wheres = append(opts.Wheres, service.WhereGroup{
			Wheres: []service.Where{{Field: cfg.Field, Operator: "eq", Value: admin.ID}},
		})
	case DataLimitAuth:
		// 文本列集合解析器（如代理按所属业务员编码归属）优先于 ID 集合之外的默认分组树推导
		if cfg.AdminIDsFunc == nil && cfg.AdminValuesFunc != nil {
			values, err := cfg.AdminValuesFunc(c.Request.Context(), admin.ID)
			if err != nil {
				return err
			}
			if values == nil {
				return nil
			}
			opts.Wheres = append(opts.Wheres, service.WhereGroup{
				Wheres: []service.Where{{Field: cfg.Field, Operator: "IN", Value: values}},
			})
			return nil
		}

		// 优先使用自定义解析器（如业务部门按公司 ID 限定），否则回退默认分组树推导
		resolve := cfg.AdminIDsFunc
		if resolve == nil {
			resolve = permission.New().GetDataLimitAdminIDs
		}
		ids, err := resolve(c.Request.Context(), admin.ID)
		if err != nil {
			return err
		}
		if ids == nil {
			// 默认实现中 nil 表示超管不限制；自定义解析器若需无数据应返回空切片
			return nil
		}
		opts.Wheres = append(opts.Wheres, service.WhereGroup{
			Wheres: []service.Where{{Field: cfg.Field, Operator: "IN", Value: ids}},
		})
	}
	return nil
}

// ApplyDataLimitFilter 暴露给自定义列表实现的数据权限过滤入口
// 与通用 List / Get 读路径共用 applyDataLimitFilter，保证覆写后的列表与框架口径一致
func (h *Handler[T]) ApplyDataLimitFilter(c *gin.Context, opts *service.Options) error {
	return h.applyDataLimitFilter(c, opts)
}

// checkDataLimitWrite 写操作（Update / Delete / Sort）前的目标行可见校验
// 仓储的写方法只按主键定位、不应用过滤条件，受限模式下的读限制无法护住写路径，
// 故此处把本次操作涉及的主键交给模块自定义的校验器判定；关闭模式、未配置校验器或未登录时放行
func (h *Handler[T]) checkDataLimitWrite(c *gin.Context, pks []string) error {
	cfg := h.cfg.DataLimit
	if cfg.Mode == DataLimitOff || cfg.WriteChecker == nil {
		return nil
	}

	admin := middleware.GetAdmin(c)
	if admin == nil {
		return nil
	}

	return cfg.WriteChecker(c.Request.Context(), admin.ID, pks)
}

// failDataLimit 数据权限相关失败的统一响应
func (h *Handler[T]) failDataLimit(c *gin.Context, err error) {
	httpx.Fail(c, httpx.WithMessage("data permission check failed: "+err.Error()))
}

// fillDataLimitField 将模型的限制字段（按 json 键匹配 field）填充为 adminID
// 字段不存在或类型非数值时静默跳过
func fillDataLimitField(modelPtr any, field string, adminID uint) {
	rv := reflect.ValueOf(modelPtr)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return
	}

	for _, f := range structx.FieldsOf(rv.Type()) {
		if f.Key != field {
			continue
		}
		setNumeric(rv.Field(f.Index), uint64(adminID))
		return
	}
}

// setNumeric 将无符号整型值写入数值字段，支持数值字段及其指针形态
// 目标不可设置或类型非数值时返回 false（指针形态不会写入指向零值的指针）
func setNumeric(target reflect.Value, v uint64) bool {
	if !target.CanSet() {
		return false
	}
	switch target.Kind() {
	case reflect.Pointer:
		elem := reflect.New(target.Type().Elem())
		if !setNumeric(elem.Elem(), v) {
			return false
		}
		target.Set(elem)
		return true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		target.SetUint(v)
		return true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		target.SetInt(int64(v))
		return true
	default:
		return false
	}
}
