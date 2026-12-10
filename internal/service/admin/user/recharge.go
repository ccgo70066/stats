package user

import (
	"context"
	"slices"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// rechargeVisibleStatus 充值记录对账口径下的订单状态：1=支付成功
const rechargeVisibleStatus = 1

// RechargeService 用户充值记录服务
// 订单数据位于外部业务库（aa_payx_order），业务员 / 业务部门位于主库，跨库无法直接 JOIN；
// 数据权限口径与用户列表完全一致（按用户所属业务员编码限定），故复用用户服务的解析能力
type RechargeService struct {
	userSvc *Service
	repo    *repoUser.RechargeRepository
}

// NewRechargeService 创建用户充值记录服务实例
func NewRechargeService(repo *repoUser.RechargeRepository, userSvc *Service) *RechargeService {
	return &RechargeService{repo: repo, userSvc: userSvc}
}

// ListRows 充值记录列表：仅取支付成功的订单且下单人为普通用户或主播（robot 等其余内部账号不计），
// 按数据权限限定可见业务员，再从主库补全业务员 / 业务部门 / 公司；另返回同口径下跨分页的充值金额合计
// 方法名避开基类的 List，以免破坏 IService 的接口实现
func (s *RechargeService) ListRows(ctx context.Context, opts service.Options, adminID uint) ([]dto.UserRechargeRow, int64, float64, error) {
	codes, unrestricted, err := s.userSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return nil, 0, 0, err
	}
	// 非超管且无任何可见业务员时直接返回空集，无需查询业务库
	if !unrestricted && len(codes) == 0 {
		return []dto.UserRechargeRow{}, 0, 0, nil
	}

	groups, err := s.buildFilters(ctx, opts.Wheres, codes, unrestricted)
	if err != nil {
		return nil, 0, 0, err
	}

	q := repoUser.RechargeQuery{
		Groups:   groups,
		Statuses: []int{rechargeVisibleStatus},
		// 口径：展示普通用户与主播的充值，robot 等其余内部账号的订单不呈现
		Types: []int{biz.UserTypeUser, biz.UserTypeAnchor},
		// 数据权限的业务员白名单已由 buildFilters 追加到 Groups（与用户列表口径一致），此处不再重复限制
		SortField: opts.SortField,
		SortDesc:  strings.EqualFold(strings.TrimSpace(opts.SortOrder), "desc"),
		Page:      opts.Page,
		Limit:     opts.Limit,
	}

	rows, total, err := s.repo.ListRows(ctx, q)
	if err != nil {
		return nil, 0, 0, err
	}

	// 与列表同一套过滤条件对充值金额求和（applyListConditions 不含分页，天然为全量命中）
	amountSum, err := s.repo.SumAmount(ctx, q)
	if err != nil {
		return nil, 0, 0, err
	}

	if err := fillRechargePromotionInfo(ctx, rows); err != nil {
		return nil, 0, 0, err
	}
	// 后台充值记录按 reorder_admin 跨主库补全操作人昵称
	if err := fillRechargeOperatorNicks(ctx, rows); err != nil {
		return nil, 0, 0, err
	}
	// 对账场景只呈现支付成功的记录，状态列恒为该值，避免历史脏数据在列表上显示成未知状态；
	// 代理用户标记与用户列表同口径（aa_user.is_agent=1），前端按此将下单用户 ID 显示为橘色
	for i := range rows {
		rows[i].Status = rechargeVisibleStatus
		rows[i].IsAgentUser = rows[i].IsAgent == 1
	}
	return rows, total, amountSum, nil
}

// buildFilters 将前端筛选条件转换为仓储过滤条件
// 伪字段 channel_id / promoter_id / company_id 解析为业务员编码 IN 条件，作用于用户的业务员列；
// 数据权限的业务员白名单同样以用户业务员列过滤，与查询条件天然取交集；
// 业务员名 / 业务部门名等跨库补出的字段不在仓储列白名单内，条件会被静默丢弃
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
			case FieldIsAgentUser:
				// 与用户列表同口径：选「是」只看代理用户（is_agent=1）；选「否」取反为 OR 组：is_agent=0 或 is_agent IS NULL；
				// 条件独立成组与其余筛选取 AND，不受所在组或/且影响
				ids := toIDs(w.Value)
				if slices.Contains(ids, 1) {
					groups = append(groups, repoUser.FilterGroup{Filters: []repoUser.Filter{
						{Field: "is_agent", Operator: "=", Value: 1},
					}})
				} else if slices.Contains(ids, 0) {
					groups = append(groups, repoUser.FilterGroup{Or: true, Filters: []repoUser.Filter{
						{Field: "is_agent", Operator: "=", Value: 0},
						{Field: "is_agent", Operator: "IS NULL"},
					}})
				}
				continue
			default:
				// 下单用户 ID 等整型列的模糊条件下发给仓储层，由仓储按方言将列转为文本后 LIKE，实现按键值片段模糊匹配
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
