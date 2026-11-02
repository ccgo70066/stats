package user

import (
	"context"
	"strconv"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// rechargeVisibleStatus 充值记录对账口径下的订单状态：1=支付成功
const rechargeVisibleStatus = 1

// RechargeService 用户充值记录服务
// 订单数据位于外部业务库（aa_payx_order），渠道 / 业务员位于主库，跨库无法直接 JOIN；
// 数据权限口径与用户列表完全一致（按用户所属渠道编码限定），故复用用户服务的解析能力
type RechargeService struct {
	userSvc *Service
	repo    *repoUser.RechargeRepository
}

// NewRechargeService 创建用户充值记录服务实例
func NewRechargeService(repo *repoUser.RechargeRepository, userSvc *Service) *RechargeService {
	return &RechargeService{repo: repo, userSvc: userSvc}
}

// ListRows 充值记录列表：仅取支付成功的订单且下单人为普通用户（主播 / robot 等内部账号不计），
// 按数据权限限定可见渠道，再从主库补全渠道 / 业务员 / 公司
// 方法名避开基类的 List，以免破坏 IService 的接口实现
func (s *RechargeService) ListRows(ctx context.Context, opts service.Options, adminID uint) ([]dto.UserRechargeRow, int64, error) {
	codes, unrestricted, err := s.userSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return nil, 0, err
	}
	// 非超管且无任何可见渠道时直接返回空集，无需查询业务库
	if !unrestricted && len(codes) == 0 {
		return []dto.UserRechargeRow{}, 0, nil
	}

	groups, err := s.buildFilters(ctx, opts.Wheres, codes, unrestricted)
	if err != nil {
		return nil, 0, err
	}

	rows, total, err := s.repo.ListRows(ctx, repoUser.RechargeQuery{
		Groups:   groups,
		Statuses: []int{rechargeVisibleStatus},
		// 口径：只展示普通用户的充值，主播 / robot 等内部账号的订单不呈现
		Types: []int{biz.UserTypeUser},
		// 数据权限的渠道白名单已由 buildFilters 追加到 Groups（与用户列表口径一致），此处不再重复限制
		SortField: opts.SortField,
		SortDesc:  strings.EqualFold(strings.TrimSpace(opts.SortOrder), "desc"),
		Page:      opts.Page,
		Limit:     opts.Limit,
	})
	if err != nil {
		return nil, 0, err
	}

	if err := fillRechargePromotionInfo(ctx, rows); err != nil {
		return nil, 0, err
	}
	// 对账场景只呈现支付成功的记录，状态列恒为该值，避免历史脏数据在列表上显示成未知状态
	for i := range rows {
		rows[i].Status = rechargeVisibleStatus
	}
	return rows, total, nil
}

// buildFilters 将前端筛选条件转换为仓储过滤条件
// 伪字段 channel_id / promoter_id / company_id 解析为渠道编码 IN 条件，作用于用户的渠道列；
// 数据权限的渠道白名单同样以用户渠道列过滤，与查询条件天然取交集；
// 渠道名 / 业务员名等跨库补出的字段不在仓储列白名单内，条件会被静默丢弃
// 时间范围（充值时间）由前端的 created_at BETWEEN 条件直接下推到订单表
func (s *RechargeService) buildFilters(ctx context.Context, wg []service.WhereGroup, permCodes []string, unrestricted bool) ([]repoUser.FilterGroup, error) {
	groups := make([]repoUser.FilterGroup, 0, len(wg)+1)

	for _, g := range wg {
		if len(g.Wheres) == 0 {
			continue
		}
		filters := make([]repoUser.Filter, 0, len(g.Wheres))
		for _, w := range g.Wheres {
			op := service.GetOperatorByAlias(w.Operator)
			if op == "" {
				continue
			}

			switch w.Field {
			case FieldChannelID, FieldPromoterID, FieldCompanyID:
				codes, err := s.userSvc.CodesByPromotionFilter(ctx, w.Field, w.Value)
				if err != nil {
					return nil, err
				}
				// 空集合以 IN (NULL) 表达「无匹配」，与权限过滤同样取交集
				filters = append(filters, repoUser.Filter{Field: "channel_code", Operator: "IN", Value: codes})
			default:
				// 快速搜索对所有参与列统一下发 ILIKE，而用户 ID 是整型列不能与模式串比较
				// 纯数字关键词收敛为等值匹配，否则丢弃该条件（同组内其余模糊条件仍然保留）
				if converted, ok := adaptIntFilter(w.Field, op, w.Value); ok {
					filters = append(filters, converted)
					continue
				}
				if dropIntLike(w.Field, op) {
					continue
				}
				filters = append(filters, repoUser.Filter{Field: w.Field, Operator: op, Value: w.Value})
			}
		}
		if len(filters) > 0 {
			groups = append(groups, repoUser.FilterGroup{Filters: filters, Or: g.Or})
		}
	}

	if !unrestricted {
		groups = append(groups, repoUser.FilterGroup{
			Filters: []repoUser.Filter{{Field: "channel_code", Operator: "IN", Value: permCodes}},
		})
	}
	return groups, nil
}

// intLikeFields 参与快速搜索的整型列，模糊匹配需收敛为等值或丢弃
var intLikeFields = map[string]struct{}{"user_id": {}}

// dropIntLike 判断整型列上的模糊条件是否必须丢弃
// 整型列与模式串比较在 MySQL 下结果不可控、PostgreSQL 直接报类型不匹配，
// 模糊操作符中只有正向匹配能被收敛为等值，其余（如 NOT ILIKE）无法等价表达，只能丢弃
func dropIntLike(field, op string) bool {
	if _, ok := intLikeFields[field]; !ok {
		return false
	}
	switch op {
	case "LIKE", "ILIKE", "NOT LIKE", "NOT ILIKE":
		return true
	}
	return false
}

// adaptIntFilter 将整型列上的模糊条件转换为等值条件，关键词非纯数字时返回 false
func adaptIntFilter(field, op string, value any) (repoUser.Filter, bool) {
	if _, ok := intLikeFields[field]; !ok {
		return repoUser.Filter{}, false
	}
	switch op {
	case "LIKE", "ILIKE":
	default:
		return repoUser.Filter{}, false
	}

	str, ok := value.(string)
	if !ok {
		return repoUser.Filter{}, false
	}
	id, err := strconv.ParseUint(strings.TrimSpace(str), 10, 64)
	if err != nil || id == 0 {
		return repoUser.Filter{}, false
	}
	return repoUser.Filter{Field: field, Operator: "=", Value: id}, true
}
