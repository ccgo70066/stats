package promotion

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoPromotion "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/promotion"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
	svcUser "github.com/ai-go-hub/ai-go-admin/internal/service/admin/user"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PromocodeService 促销码服务
// 数据位于外部业务库（aa_payx_promocode），所属用户的可见范围以业务员编码为准，
// 数据权限口径与用户列表 / 充值记录完全一致，故复用用户服务的解析能力
type PromocodeService struct {
	service.IService[biz.PayxPromocode]
	repo    *repoPromotion.PromocodeRepository
	userSvc *svcUser.Service
}

// NewPromocodeService 创建促销码服务实例
func NewPromocodeService(repo *repoPromotion.PromocodeRepository, userSvc *svcUser.Service) *PromocodeService {
	return &PromocodeService{
		IService: service.NewService[biz.PayxPromocode](repo),
		repo:     repo,
		userSvc:  userSvc,
	}
}

// ListRows 促销码列表：按数据权限限定所属用户的可见业务员，再从主库补全业务员 / 业务部门 / 公司名称
func (s *PromocodeService) ListRows(ctx context.Context, opts service.Options, adminID uint) ([]dto.PromocodeRow, int64, error) {
	codes, unrestricted, err := s.userSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return nil, 0, err
	}
	// 非超管且无任何可见业务员时直接返回空集，无需查询业务库
	if !unrestricted && len(codes) == 0 {
		return []dto.PromocodeRow{}, 0, nil
	}

	groups, err := s.buildFilters(ctx, opts.Wheres, codes, unrestricted)
	if err != nil {
		return nil, 0, err
	}

	rows, total, err := s.repo.ListRows(ctx, repoPromotion.PromocodeQuery{
		Groups:    groups,
		SortField: opts.SortField,
		SortDesc:  strings.EqualFold(strings.TrimSpace(opts.SortOrder), "desc"),
		Page:      opts.Page,
		Limit:     opts.Limit,
	})
	if err != nil {
		return nil, 0, err
	}

	if err := s.fillPromotionInfo(ctx, rows); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// buildFilters 将前端筛选条件转换为仓储过滤条件
// 伪字段 channel_id / promoter_id / company_id 解析为业务员编码 IN 条件，作用于联查用户的业务员列；
// 数据权限的业务员白名单同样以业务员列过滤，与查询条件天然取交集；
// 整型列（如 user_id）的模糊条件原样下推，由仓储按方言转文本后 LIKE
func (s *PromocodeService) buildFilters(ctx context.Context, wg []service.WhereGroup, permCodes []string, unrestricted bool) ([]repoPromotion.PromocodeFilterGroup, error) {
	groups := make([]repoPromotion.PromocodeFilterGroup, 0, len(wg)+1)

	for _, g := range wg {
		if len(g.Wheres) == 0 {
			continue
		}
		filters := make([]repoPromotion.PromocodeFilter, 0, len(g.Wheres))
		for _, w := range g.Wheres {
			op := service.GetOperatorByAlias(w.Operator)
			if op == "" {
				continue
			}

			switch w.Field {
			case svcUser.FieldChannelID, svcUser.FieldPromoterID, svcUser.FieldCompanyID:
				codes, err := s.userSvc.CodesByPromotionFilter(ctx, w.Field, w.Value)
				if err != nil {
					return nil, err
				}
				// 空集合以 IN (NULL) 表达「无匹配」，与权限过滤同样取交集
				filters = append(filters, repoPromotion.PromocodeFilter{Field: "channel_code", Operator: "IN", Value: codes})
			default:
				// user_id 等整型列的模糊条件下发给仓储层，由仓储按方言将列转为文本后 LIKE，实现按键值片段模糊匹配
				filters = append(filters, repoPromotion.PromocodeFilter{Field: w.Field, Operator: op, Value: w.Value})
			}
		}
		if len(filters) > 0 {
			groups = append(groups, repoPromotion.PromocodeFilterGroup{Filters: filters, Or: g.Or})
		}
	}

	if !unrestricted {
		groups = append(groups, repoPromotion.PromocodeFilterGroup{
			Filters: []repoPromotion.PromocodeFilter{{Field: "channel_code", Operator: "IN", Value: permCodes}},
		})
	}
	return groups, nil
}

// Create 新增促销码：所属用户须在数据权限可见范围内，比例类型受 promocode_max_limit 封顶，编码全表唯一
func (s *PromocodeService) CreateRow(ctx context.Context, adminID uint, req dto.PromocodeFormRequest) error {
	code := strings.TrimSpace(req.Code)
	if code == "" {
		return errors.New("promo code must not be empty")
	}

	if err := s.assertValue(ctx, req.Type, req.Value); err != nil {
		return err
	}
	if err := s.assertUserVisible(ctx, adminID, req.UserID); err != nil {
		return err
	}
	if err := s.ensureUniqueCode(ctx, code, ""); err != nil {
		return err
	}

	entity := biz.PayxPromocode{
		UserID: req.UserID,
		Code:   code,
		Type:   req.Type,
		Value:  req.Value,
		Status: req.Status,
	}
	// 仅写入可编辑列，create_time / use_count / total_amount 交由业务库默认值与业务系统维护
	return gorm.G[biz.PayxPromocode](s.repo.DB().WithContext(ctx)).
		Select("user_id", "code", "type", "value", "status").Create(ctx, &entity)
}

// Update 编辑促销码：目标记录与新的所属用户均须在数据权限可见范围内，比例类型同样封顶
func (s *PromocodeService) UpdateRow(ctx context.Context, adminID uint, pk string, req dto.PromocodeFormRequest) error {
	code := strings.TrimSpace(req.Code)
	if code == "" {
		return errors.New("promo code must not be empty")
	}

	// 目标记录本身须在可见范围内（以其当前所属用户的业务员判定）
	if err := s.assertPromocodeVisible(ctx, adminID, pk); err != nil {
		return err
	}
	if err := s.assertValue(ctx, req.Type, req.Value); err != nil {
		return err
	}
	if err := s.assertUserVisible(ctx, adminID, req.UserID); err != nil {
		return err
	}
	if err := s.ensureUniqueCode(ctx, code, pk); err != nil {
		return err
	}

	asgs := []clause.Assigner{
		clause.Assignment{Column: clause.Column{Name: "user_id"}, Value: req.UserID},
		clause.Assignment{Column: clause.Column{Name: "code"}, Value: code},
		clause.Assignment{Column: clause.Column{Name: "type"}, Value: req.Type},
		clause.Assignment{Column: clause.Column{Name: "value"}, Value: req.Value},
		clause.Assignment{Column: clause.Column{Name: "status"}, Value: req.Status},
	}
	_, err := gorm.G[biz.PayxPromocode](s.repo.DB().WithContext(ctx)).
		Where("id = ?", pk).
		Set(asgs...).Update(ctx)
	return err
}

// Delete 删除促销码：已有使用次数的不允许删除，并批量校验每条记录所属用户是否在数据权限可见范围内
func (s *PromocodeService) DeleteRows(ctx context.Context, adminID uint, pks []string) error {
	if len(pks) == 0 {
		return errors.New("please select records to delete")
	}

	// 已被使用过的促销码涉及业务数据，不允许删除
	used, err := s.repo.UsedCountByPks(ctx, pks)
	if err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("%d promo codes have been used and cannot be deleted", used)
	}

	codes, unrestricted, err := s.userSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return err
	}
	if !unrestricted {
		ids, err := s.repo.UserIDsByPks(ctx, pks)
		if err != nil {
			return err
		}
		for _, uid := range ids {
			ch, found, err := s.repo.UserChannelCode(ctx, uid)
			if err != nil {
				return err
			}
			if !found || !slices.Contains(codes, ch) {
				return errors.New("some promo codes are not allowed to operate, check their owners")
			}
		}
	}

	_, err = gorm.G[biz.PayxPromocode](s.repo.DB().WithContext(ctx)).
		Where("id IN ?", pks).Delete(ctx)
	return err
}

// MaxLimit 返回比例类型的封顶值与配置是否存在，供前端表单设置输入上限
func (s *PromocodeService) MaxLimit(ctx context.Context) (float64, bool, error) {
	return s.repo.MaxRatioLimit(ctx)
}

// GetRow 取单条促销码（编辑回显），并校验其数据权限可见性
func (s *PromocodeService) GetRow(ctx context.Context, adminID uint, pk string) (*dto.PromocodeRow, error) {
	if err := s.assertPromocodeVisible(ctx, adminID, pk); err != nil {
		return nil, err
	}
	row, err := gorm.G[biz.PayxPromocode](s.repo.DB().WithContext(ctx)).Where("id = ?", pk).First(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errors.New("record not found")
	}
	if err != nil {
		return nil, err
	}

	out := &dto.PromocodeRow{PayxPromocode: row}
	if ch, found, err := s.repo.UserChannelCode(ctx, row.UserID); err == nil && found {
		out.ChannelCode = ch
	}
	rows := []dto.PromocodeRow{*out}
	if err := s.fillPromotionInfo(ctx, rows); err == nil {
		out.PromotionInfo = rows[0].PromotionInfo
	}
	return out, nil
}

// assertValue 校验数值：比例类型受 promocode_max_limit 封顶，固定类型为金额不封顶；数值不得为负
func (s *PromocodeService) assertValue(ctx context.Context, promoType int, value float64) error {
	if value < 0 {
		return errors.New("value must not be negative")
	}
	if promoType != biz.PromocodeTypeRatio {
		return nil
	}
	max, ok, err := s.repo.MaxRatioLimit(ctx)
	if err != nil {
		return err
	}
	// 配置缺失或不可解析时不设上限，交由业务系统兜底
	if ok && value > max {
		return fmt.Errorf("ratio must not exceed the limit %v%%", max)
	}
	return nil
}

// assertUserVisible 校验目标用户是否存在且在当前管理员数据权限可见范围内
func (s *PromocodeService) assertUserVisible(ctx context.Context, adminID uint, userID int) error {
	codes, unrestricted, err := s.userSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return err
	}
	ch, found, err := s.repo.UserChannelCode(ctx, userID)
	if err != nil {
		return err
	}
	if !found {
		return errors.New("owning user not found")
	}
	if !unrestricted && !slices.Contains(codes, ch) {
		return errors.New("no permission to create promo codes for this user")
	}
	return nil
}

// assertPromocodeVisible 校验指定促销码记录当前所属用户是否在数据权限可见范围内
func (s *PromocodeService) assertPromocodeVisible(ctx context.Context, adminID uint, pk string) error {
	codes, unrestricted, err := s.userSvc.VisibleChannelCodes(ctx, adminID)
	if err != nil {
		return err
	}
	if unrestricted {
		return nil
	}

	row, err := gorm.G[biz.PayxPromocode](s.repo.DB().WithContext(ctx)).Where("id = ?", pk).First(ctx)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("record not found")
	}
	if err != nil {
		return err
	}
	ch, found, err := s.repo.UserChannelCode(ctx, row.UserID)
	if err != nil {
		return err
	}
	if !found || !slices.Contains(codes, ch) {
		return errors.New("no permission to operate this promo code")
	}
	return nil
}

// ensureUniqueCode 促销码判重，excludePK 非空时排除自身（编辑态允许保留原编码）
func (s *PromocodeService) ensureUniqueCode(ctx context.Context, code, excludePK string) error {
	q := gorm.G[biz.PayxPromocode](s.repo.DB().WithContext(ctx)).Where("code = ?", code)
	if excludePK != "" {
		q = q.Where("id <> ?", excludePK)
	}
	n, err := q.Count(ctx, "id")
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("promo code already exists: %s", code)
	}
	return nil
}

// fillPromotionInfo 按业务员编码从主库批量补全业务员 / 业务部门 / 公司名称
func (s *PromocodeService) fillPromotionInfo(ctx context.Context, rows []dto.PromocodeRow) error {
	if len(rows) == 0 {
		return nil
	}
	codes := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.ChannelCode != "" {
			codes = append(codes, row.ChannelCode)
		}
	}
	infoByCode, err := lookupPromotionInfo(ctx, codes)
	if err != nil {
		return err
	}
	for i := range rows {
		rows[i].PromotionInfo = infoByCode[rows[i].ChannelCode]
	}
	return nil
}

// lookupPromotionInfo 按业务员编码从主库查询「业务员编码 → 业务员/业务部门/公司名」映射
// 与用户列表口径一致：公司取业务部门记录上的所属公司，未绑定公司时留空
func lookupPromotionInfo(ctx context.Context, codes []string) (map[string]dto.PromotionInfo, error) {
	result := make(map[string]dto.PromotionInfo)
	// 去重
	uniq := make([]string, 0, len(codes))
	seen := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		uniq = append(uniq, c)
	}
	if len(uniq) == 0 {
		return result, nil
	}

	db := database.DB().WithContext(ctx)
	channels, err := gorm.G[model.PromotionChannel](db).Where("code IN ?", uniq).Find(ctx)
	if err != nil {
		return nil, err
	}
	channelByCode := make(map[string]model.PromotionChannel, len(channels))
	promoterIDs := make([]int64, 0, len(channels))
	for _, ch := range channels {
		if ch.Code != nil {
			channelByCode[*ch.Code] = ch
		}
		promoterIDs = append(promoterIDs, ch.PromoterID)
	}

	promoters, err := gorm.G[model.PromotionPromoter](db).Where("id IN ?", promoterIDs).Find(ctx)
	if err != nil {
		return nil, err
	}
	promoterByID := make(map[int64]model.PromotionPromoter, len(promoters))
	companyIDs := make([]int64, 0, len(promoters))
	for _, p := range promoters {
		promoterByID[int64(p.ID)] = p
		if p.CompanyID > 0 {
			companyIDs = append(companyIDs, p.CompanyID)
		}
	}

	companies, err := gorm.G[model.PromotionCompany](db).Where("id IN ?", companyIDs).Find(ctx)
	if err != nil {
		return nil, err
	}
	companyNameByID := make(map[int64]string, len(companies))
	for _, c := range companies {
		companyNameByID[int64(c.ID)] = c.Name
	}

	for code, ch := range channelByCode {
		info := dto.PromotionInfo{ChannelName: ch.Name}
		if p, ok := promoterByID[ch.PromoterID]; ok {
			info.PromoterName = p.Name
			info.CompanyName = companyNameByID[p.CompanyID]
		}
		result[code] = info
	}
	return result, nil
}
