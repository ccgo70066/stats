package user

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/permission"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	repoUser "github.com/ai-go-hub/ai-go-admin/internal/repository/admin/user"
	"github.com/ai-go-hub/ai-go-admin/internal/service"

	"gorm.io/gorm"
)

// 业务员类筛选的伪字段名：前端以这三个字段筛选，服务层解析为主库业务员编码集合后再过滤业务库
// 导出供充值记录等同样以业务员编码限定可见范围的业务库列表复用
const (
	FieldChannelID  = "channel_id"
	FieldPromoterID = "promoter_id"
	FieldCompanyID  = "company_id"
)

// 业务库列表可筛选的行数据伪字段名：作用于跨库补全出的行数据，由服务层解析后下推为真实列条件
const (
	FieldUserID   = "user_id"
	FieldNickName = "nickname"
	// FieldAgentUserID 前端搜索的「所属代理用户ID」伪字段：业务库以 aa_user.agent_id 存代理记录主键，
	// 与主库 promotion_agent.user_id 一一对应，服务层先按 user_id 定位到一批 agent_id 再下推 IN 条件
	FieldAgentUserID = "agent_user_id"
	// FieldIsAgentUser 前端搜索的「代理用户」伪字段：口径与列表染色一致（parent_id=0 且 agent_id>0），
	// 非真实单列，由服务层展开为真实列的复合条件组下推
	FieldIsAgentUser = "is_agent_user"
)

// Service 业务用户服务
// 用户数据位于外部业务库，且业务员/业务部门/公司位于主库，跨库无法直接 JOIN，
// 因此本模块以自定义方法为主，泛型基类仅作为分层约定与后续扩展的底座
type Service struct {
	service.IService[biz.User]
	repo   *repoUser.UserRepository
	logSvc service.IService[biz.UserBusinessLog]
}

// NewService 创建业务用户服务实例
func NewService(repo *repoUser.UserRepository, logRepo *repoUser.UserBusinessLogRepository) *Service {
	return &Service{
		IService: service.NewService[biz.User](repo),
		repo:     repo,
		logSvc:   service.NewService[biz.UserBusinessLog](logRepo),
	}
}

// ListRows 用户列表：所有角色不做数据权限范围控制，可查看包含空渠道在内的所有用户，
// 再从主库补全业务员/业务部门/公司名称
// 返回的是跨库拼接的行数据（dto.UserRow），方法名避开基类的 List，以免破坏 IService 的接口实现
func (s *Service) ListRows(ctx context.Context, opts service.Options, adminID uint) ([]dto.UserRow, int64, error) {
	groups, err := s.buildFilters(ctx, opts.Wheres, nil, true)
	if err != nil {
		return nil, 0, err
	}

	rows, total, err := s.repo.ListRows(ctx, repoUser.ListQuery{
		Groups: groups,
		// 展示口径：仅普通用户与主播，robot 等其他类型不列入
		Types:     []int{biz.UserTypeUser, biz.UserTypeAnchor},
		SortField: opts.SortField,
		SortDesc:  strings.EqualFold(strings.TrimSpace(opts.SortOrder), "desc"),
		Page:      opts.Page,
		Limit:     opts.Limit,
	})
	if err != nil {
		return nil, 0, err
	}

	// 代理用户标记：绑定代理且无上级的主账号（parent_id=0 且 agent_id>0），前端按此将 ID 显示为橘色，
	// 与搜索伪字段 is_agent_user 的下推条件同口径
	for i := range rows {
		rows[i].IsAgentUser = rows[i].AgentID > 0 && rows[i].ParentID == 0
	}

	if err := s.fillPromotionInfo(ctx, rows); err != nil {
		return nil, 0, err
	}
	if err := s.fillAgentUserIDs(ctx, rows); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// buildFilters 将前端筛选条件转换为仓储过滤条件
// 伪字段 channel_id / promoter_id / company_id 解析为 channel_code IN 条件，
// 与数据权限的业务员白名单以 AND 叠加（等价于取交集）；整型列（如 ID）的模糊条件原样下推，由仓储按方言转文本后 LIKE；其余字段交由仓储列白名单映射
func (s *Service) buildFilters(ctx context.Context, wg []service.WhereGroup, permCodes []string, unrestricted bool) ([]repoUser.FilterGroup, error) {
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
				codes, err := s.CodesByPromotionFilter(ctx, w.Field, w.Value)
				if err != nil {
					return nil, err
				}
				// 空集合以 IN (NULL) 表达「无匹配」，与权限过滤同样取交集
				filters = append(filters, repoUser.Filter{Field: "channel_code", Operator: "IN", Value: codes})
			case FieldAgentUserID:
				ids, err := s.agentIDsByUserID(ctx, w.Value)
				if err != nil {
					return nil, err
				}
				// 同上：命中为空时以 IN (NULL) 表达「无匹配」（已确认操作符为 eq，展开为 IN 只为与行数据同列口径）
				filters = append(filters, repoUser.Filter{Field: "agent_id", Operator: "IN", Value: ids})
			case FieldIsAgentUser:
				// 选「是」只看代理用户（AND 组：parent_id=0 且 agent_id>0，agent_id 可空，>0 比较天然排除 NULL）；
				// 选「否」取反为 OR 组：parent_id>0 或 agent_id=0 或 agent_id IS NULL；条件独立成组与其余筛选取 AND，不受所在组或/且影响
				ids := toIDs(w.Value)
				if slices.Contains(ids, 1) {
					groups = append(groups, repoUser.FilterGroup{Filters: []repoUser.Filter{
						{Field: "parent_id", Operator: "=", Value: 0},
						{Field: "agent_id", Operator: ">", Value: 0},
					}})
				} else if slices.Contains(ids, 0) {
					groups = append(groups, repoUser.FilterGroup{Or: true, Filters: []repoUser.Filter{
						{Field: "parent_id", Operator: ">", Value: 0},
						{Field: "agent_id", Operator: "=", Value: 0},
						{Field: "agent_id", Operator: "IS NULL"},
					}})
				}
				continue
			default:
				// ID 等整型列的模糊条件下发给仓储层，由仓储按方言将列转为文本后 LIKE，实现按键值片段模糊匹配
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

// CodesByPromotionFilter 解析业务员类筛选值为业务员编码集合
// channel_id 取所选业务员自身；promoter_id 取该业务部门及其全部下级（沿 pid 树，选中部门即命中下级业务部门）的业务员；
// company_id 取该公司名下全部业务部门的业务员
func (s *Service) CodesByPromotionFilter(ctx context.Context, field string, value any) ([]string, error) {
	ids := toIDs(value)
	if len(ids) == 0 {
		return nil, nil
	}

	db := database.DB().WithContext(ctx)
	promoterIDs := ids
	switch field {
	case FieldCompanyID:
		promoters, err := gorm.G[model.PromotionPromoter](db).Where("company_id IN ?", ids).Find(ctx)
		if err != nil {
			return nil, err
		}
		promoterIDs = make([]int64, 0, len(promoters))
		for _, p := range promoters {
			promoterIDs = append(promoterIDs, int64(p.ID))
		}
	case FieldPromoterID:
		// 业务部门条件展开为「自身与全部下级」：业务员挂在叶子业务部门名下，选中部门节点才能命中其下级业务部门的业务员，
		// 与业务员下拉及数据权限（沿 pid 树）口径一致
		all, err := gorm.G[model.PromotionPromoter](db).Find(ctx)
		if err != nil {
			return nil, err
		}
		promoterIDs = descendantIDs(all, ids)
	}

	q := gorm.G[model.PromotionChannel](db)
	var (
		channels []model.PromotionChannel
		err      error
	)
	if field == FieldChannelID {
		channels, err = q.Where("id IN ?", ids).Find(ctx)
	} else {
		channels, err = q.Where("promoter_id IN ?", promoterIDs).Find(ctx)
	}
	if err != nil {
		return nil, err
	}

	codes := make([]string, 0, len(channels))
	for _, ch := range channels {
		if ch.Code != nil {
			codes = append(codes, *ch.Code)
		}
	}
	return codes, nil
}

// fillPromotionInfo 为用户列表行按业务员编码补全推广信息
func (s *Service) fillPromotionInfo(ctx context.Context, rows []dto.UserRow) error {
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

// fillAgentUserIDs 为用户列表行按 aa_user.agent_id 跨库补全所属代理用户 ID（promotion_agent.user_id）
// 同一页可能多行指向同一代理，先去重再一次 IN 查询，避免 N+1；命中不到的 agent_id 保持 AgentUserID = 0
func (s *Service) fillAgentUserIDs(ctx context.Context, rows []dto.UserRow) error {
	if len(rows) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		if row.AgentID != 0 {
			ids = append(ids, row.AgentID)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	agents, err := gorm.G[model.PromotionAgent](database.DB().WithContext(ctx)).
		Select("id", "user_id").
		Where("id IN ?", uniqInt64(ids)).
		Find(ctx)
	if err != nil {
		return err
	}
	userIDByAgent := make(map[int64]int64, len(agents))
	for _, a := range agents {
		userIDByAgent[int64(a.ID)] = a.UserID
	}
	for i := range rows {
		if uid, ok := userIDByAgent[rows[i].AgentID]; ok {
			rows[i].AgentUserID = uid
		}
	}
	return nil
}

// agentIDsByUserID 搜索伪字段 agent_user_id 解析：按 promotion_agent.user_id 定位一批 agent_id，
// 供业务库下推 agent_id IN (…)，与行数据补全共用同一关联链（aa_user.agent_id ↔ promotion_agent.id）
func (s *Service) agentIDsByUserID(ctx context.Context, value any) ([]int64, error) {
	userIDs := toIDs(value)
	if len(userIDs) == 0 {
		return nil, nil
	}
	agents, err := gorm.G[model.PromotionAgent](database.DB().WithContext(ctx)).
		Select("id").
		Where("user_id IN ?", userIDs).
		Find(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(agents))
	for _, a := range agents {
		ids = append(ids, int64(a.ID))
	}
	return ids, nil
}

// fillRechargeOperatorNicks 仅为后台充值记录（is_reorder=2）按 reorder_admin（本项目主库 admins 表 ID）跨库补全操作人昵称，
// 其余类型不展示；同页多条同一操作人去重后一次 IN 查询避免 N+1
func fillRechargeOperatorNicks(ctx context.Context, rows []dto.UserRechargeRow) error {
	if len(rows) == 0 {
		return nil
	}
	isBackend := func(row dto.UserRechargeRow) bool {
		return row.IsReorder == biz.PayOrderReorderBackendRecharge && row.ReorderAdmin != 0
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		if isBackend(row) {
			ids = append(ids, row.ReorderAdmin)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	admins, err := gorm.G[model.Admin](database.DB().WithContext(ctx)).
		Select("id", "nickname").
		Where("id IN ?", uniqInt64(ids)).
		Find(ctx)
	if err != nil {
		return err
	}
	nickByID := make(map[int64]string, len(admins))
	for _, a := range admins {
		nickByID[int64(a.ID)] = a.Nickname
	}
	for i := range rows {
		if !isBackend(rows[i]) {
			continue
		}
		if nick, ok := nickByID[rows[i].ReorderAdmin]; ok {
			rows[i].OperatorNick = nick
		}
	}
	return nil
}

// fillRechargePromotionInfo 为充值记录行按业务员编码补全推广信息
func fillRechargePromotionInfo(ctx context.Context, rows []dto.UserRechargeRow) error {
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

// lookupPromotionInfo 按业务员编码从主库批量查询业务员、业务部门与公司名称，返回「业务员编码 → 推广信息」映射
// 公司取业务部门记录上的所属公司（promotion_promoter.company_id），未绑定公司时留空；
// 业务员 / 业务部门 / 公司位于主库，业务库 SQL 无法直接 JOIN，故统一在此跨库补全
func lookupPromotionInfo(ctx context.Context, codes []string) (map[string]dto.PromotionInfo, error) {
	result := make(map[string]dto.PromotionInfo)
	codes = uniqStrings(codes)
	if len(codes) == 0 {
		return result, nil
	}

	db := database.DB().WithContext(ctx)
	channels, err := gorm.G[model.PromotionChannel](db).Where("code IN ?", codes).Find(ctx)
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

	// 业务部门所属公司，单独一次查询避免逐行取数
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

// VisibleChannelCodes 解析当前管理员可见的业务员编码集合，供充值记录等以同一口径限定数据范围
func (s *Service) VisibleChannelCodes(ctx context.Context, adminID uint) (codes []string, unrestricted bool, err error) {
	return s.visibleChannelCodes(ctx, adminID)
}

// visibleChannelCodes 解析当前管理员可见的业务员编码集合，实现「管理员看全部、公司看名下业务部门、部门看下级业务部门、业务员只看自身」：
// 超管返回 unrestricted=true 不受限；其余账号按最窄口径优先取第一个命中的绑定身份：
// 绑定业务员（promotion_channel.admin_id）时只开放自身名下业务员的编码；
// 否则以绑定的业务部门记录（promotion_promoter.admin_id）为根，沿 pid 树向下收集自身与全部下级（部门 → 业务部门）所拥有业务员的编码；
// 未绑定业务部门但绑定了公司（promotion_company.admin_id）的账号，开放公司名下全部业务部门对接业务员的用户；
// 三类绑定都没有的管理员返回空切片而非 nil，表示无任何可见数据而非不限制
func (s *Service) visibleChannelCodes(ctx context.Context, adminID uint) (codes []string, unrestricted bool, err error) {
	super, err := permission.New().IsSuperAdmin(ctx, adminID)
	if err != nil {
		return nil, false, err
	}
	if super {
		return nil, true, nil
	}

	db := database.DB().WithContext(ctx)

	// 业务员账号：只看自身名下（同部门的其他业务员不可见），口径与业务员列表的 VisibleChannelIDs 一致
	ownChannels, err := gorm.G[model.PromotionChannel](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	if len(ownChannels) > 0 {
		return channelCodes(ownChannels), false, nil
	}

	own, err := gorm.G[model.PromotionPromoter](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	if len(own) == 0 {
		// 未绑定业务部门的账号：绑定公司时开放公司业务部门对接业务员下的用户，否则无可见数据
		return s.companyChannelCodes(ctx, db, adminID)
	}

	all, err := gorm.G[model.PromotionPromoter](db).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	roots := make([]int64, 0, len(own))
	for _, p := range own {
		roots = append(roots, int64(p.ID))
	}

	channels, err := gorm.G[model.PromotionChannel](db).
		Where("promoter_id IN ?", descendantIDs(all, roots)).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	return channelCodes(channels), false, nil
}

// companyChannelCodes 公司账号的数据权限口径：取当前管理员绑定的公司（promotion_company.admin_id），
// 收集这些公司名下全部业务部门（部门与业务部门整棵树）对接业务员的编码，与业务员列表口径一致；
// 未绑定公司的账号返回空切片而非 nil，表示无任何可见数据而非不受限
func (s *Service) companyChannelCodes(ctx context.Context, db *gorm.DB, adminID uint) (codes []string, unrestricted bool, err error) {
	companies, err := gorm.G[model.PromotionCompany](db).Where("admin_id = ?", adminID).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	if len(companies) == 0 {
		return []string{}, false, nil
	}

	companyIDs := make([]int64, 0, len(companies))
	for _, c := range companies {
		companyIDs = append(companyIDs, int64(c.ID))
	}
	promoters, err := gorm.G[model.PromotionPromoter](db).Where("company_id IN ?", companyIDs).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	promoterIDs := make([]int64, 0, len(promoters))
	for _, p := range promoters {
		promoterIDs = append(promoterIDs, int64(p.ID))
	}
	if len(promoterIDs) == 0 {
		return []string{}, false, nil
	}

	channels, err := gorm.G[model.PromotionChannel](db).Where("promoter_id IN ?", promoterIDs).Find(ctx)
	if err != nil {
		return nil, false, err
	}
	return channelCodes(channels), false, nil
}

// channelCodes 提取业务员记录上非空的编码集合
func channelCodes(channels []model.PromotionChannel) []string {
	codes := make([]string, 0, len(channels))
	for _, ch := range channels {
		if ch.Code != nil && *ch.Code != "" {
			codes = append(codes, *ch.Code)
		}
	}
	return codes
}

// assertUserVisible 校验目标用户是否在当前管理员的数据权限范围内，返回用户记录
func (s *Service) assertUserVisible(ctx context.Context, adminID uint, userID uint) (*biz.User, error) {
	user, err := gorm.G[biz.User](s.repo.DB().WithContext(ctx)).Where("id = ?", userID).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("user not found")
		}
		return nil, err
	}

	codes, unrestricted, err := s.visibleChannelCodes(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if !unrestricted && !slices.Contains(codes, user.ChannelCode) {
		return nil, errors.New("no permission to operate this user")
	}
	return &user, nil
}

// descendantIDs 从业务部门全量列表中，自给定的根节点向下收集自身与全部下级节点 ID
// pid 指向自身或形成环路的节点将被跳过，避免异常数据导致死循环
func descendantIDs(all []model.PromotionPromoter, roots []int64) []int64 {
	childrenByPid := make(map[int64][]int64, len(all))
	for _, p := range all {
		childrenByPid[p.PID] = append(childrenByPid[p.PID], int64(p.ID))
	}

	seen := make(map[int64]struct{}, len(all))
	queue := append([]int64{}, roots...)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		queue = append(queue, childrenByPid[id]...)
	}

	ids := make([]int64, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	return ids
}

// parseID 解析路径主键参数
func parseID(pk string) (uint, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(pk), 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("invalid user ID")
	}
	return uint(id), nil
}

// toIDs 将筛选值（数值 / 字符串 / 数组）统一转换为 ID 列表，无法解析的值被忽略
func toIDs(value any) []int64 {
	var ids []int64
	appendOne := func(v any) {
		switch t := v.(type) {
		case int:
			ids = append(ids, int64(t))
		case int64:
			ids = append(ids, t)
		case float64:
			ids = append(ids, int64(t))
		case string:
			if n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64); err == nil {
				ids = append(ids, n)
			}
		}
	}

	if slice, ok := value.([]any); ok {
		for _, v := range slice {
			appendOne(v)
		}
	} else {
		appendOne(value)
	}
	return ids
}

// uniqStrings 去重并保持首次出现顺序
func uniqStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// uniqInt64 去重 int64 切片，保持首次出现顺序，供跨库批量查询避免重复参数
func uniqInt64(in []int64) []int64 {
	seen := make(map[int64]struct{}, len(in))
	out := make([]int64, 0, len(in))
	for _, v := range in {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}
