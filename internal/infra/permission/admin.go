package permission

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model"

	"gorm.io/gorm"
)

// 规则状态常量，与 model.AdminRule.Status 对齐
const (
	RuleStatusDisabled uint8 = 0 // 禁用
	RuleStatusEnabled  uint8 = 1 // 启用
)

// Permission 权限规则管理器，通过管理员分组和权限规则表进行权限判断
type Permission struct{}

// New 创建 Permission 实例
func New() *Permission {
	return &Permission{}
}

// GetGroups 根据管理员 ID 获取管理员的分组列表（仅返回启用状态的分组）
func (p *Permission) GetGroups(ctx context.Context, adminId uint) ([]model.AdminGroup, error) {
	// 1. 查询管理员的分组关系
	accesses, err := gorm.G[model.AdminGroupAccess](database.DB()).Where("uid = ?", adminId).Find(ctx)
	if err != nil {
		return nil, err
	}

	if len(accesses) == 0 {
		return nil, nil
	}

	// 2. 收集分组 ID
	groupIDs := make([]uint, len(accesses))
	for i, acc := range accesses {
		groupIDs[i] = acc.GroupID
	}

	// 3. 查询启用状态的分组
	groups, err := gorm.G[model.AdminGroup](database.DB()).Where("id IN ? AND status = 1", groupIDs).Find(ctx)
	if err != nil {
		return nil, err
	}

	return groups, nil
}

// IsSuperAdmin 是否超级管理员
func (p *Permission) IsSuperAdmin(ctx context.Context, adminId uint) (bool, error) {
	groups, err := p.GetGroups(ctx, adminId)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(groups, isSuperAdminGroup), nil
}

// GetRuleIds 根据管理员用户 ID 获取管理员的权限规则 ID（去重）
func (p *Permission) GetRuleIds(ctx context.Context, adminId uint, ruleStatus *uint8) ([]uint, error) {
	groups, err := p.GetGroups(ctx, adminId)
	if err != nil {
		return nil, err
	}

	return p.ruleIdsFromGroups(ctx, groups, ruleStatus)
}

// GetRules 根据管理员 ID 获取管理员拥有的权限规则列表
func (p *Permission) GetRules(ctx context.Context, adminId uint, ruleStatus *uint8) ([]model.AdminRule, error) {
	groups, err := p.GetGroups(ctx, adminId)
	if err != nil {
		return nil, err
	}

	ruleIDs, err := p.ruleIdsFromGroups(ctx, groups, ruleStatus)
	if err != nil {
		return nil, err
	}

	if len(ruleIDs) == 0 {
		return nil, nil
	}

	q := gorm.G[model.AdminRule](database.DB()).Where("id IN ?", ruleIDs)
	if ruleStatus != nil {
		q = q.Where("status = ?", *ruleStatus)
	}
	rules, err := q.Order("weigh desc").Find(ctx)
	if err != nil {
		return nil, err
	}

	return rules, nil
}

// Check 检查管理员是否拥有指定名称的权限规则
// ruleNames 为待检查的权限节点名称列表，op 取值 "OR" 或 "AND"（默认），
// OR 表示任意一个命中即返回 true，AND 表示必须全部命中才返回 true
func (p *Permission) Check(ctx context.Context, adminId uint, ruleNames []string, op string) (bool, error) {
	if len(ruleNames) == 0 {
		return false, nil
	}

	// 将 op 转小写后，只能是 or 或 and
	op = strings.ToLower(op)
	if op != "or" {
		op = "and"
	}

	groups, err := p.GetGroups(ctx, adminId)
	if err != nil {
		return false, err
	}

	// 超管则提前短路
	if slices.ContainsFunc(groups, isSuperAdminGroup) {
		return true, nil
	}

	ruleIDs, err := p.ruleIdsFromGroups(ctx, groups, new(RuleStatusEnabled))
	if err != nil {
		return false, err
	}

	if len(ruleIDs) == 0 {
		return false, nil
	}

	rules, err := gorm.G[model.AdminRule](database.DB()).
		Where("id IN ? AND name IN ? AND status = ?", ruleIDs, ruleNames, RuleStatusEnabled).
		Find(ctx)
	if err != nil {
		return false, err
	}

	if op == "or" {
		return len(rules) > 0, nil
	}
	return len(rules) == len(ruleNames), nil
}

// isSuperAdminGroup 判断分组是否拥有全部权限（即超管，Rules 字段值为 "*"）
func isSuperAdminGroup(group model.AdminGroup) bool {
	return group.Rules != nil && *group.Rules == "*"
}

// ruleIdsFromGroups 从管理分组列表中提取权限规则 ID，
// 遇到通配符分组（超管）则返回全部规则 ID
func (p *Permission) ruleIdsFromGroups(ctx context.Context, groups []model.AdminGroup, ruleStatus *uint8) ([]uint, error) {
	if slices.ContainsFunc(groups, isSuperAdminGroup) {
		return p.AllRuleIDs(ctx, ruleStatus)
	}

	ruleIDSet := make(map[uint]struct{})
	for _, group := range groups {
		if group.Rules == nil || *group.Rules == "" {
			continue
		}

		for part := range strings.SplitSeq(*group.Rules, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}

			id, err := strconv.ParseUint(part, 10, 32)
			if err != nil {
				continue
			}
			ruleIDSet[uint(id)] = struct{}{}
		}
	}

	ruleIDs := make([]uint, 0, len(ruleIDSet))
	for id := range ruleIDSet {
		ruleIDs = append(ruleIDs, id)
	}

	return ruleIDs, nil
}

// AllRuleIDs 返回全部规则 ID，
// ruleStatus 为 nil 时不按状态过滤
func (p *Permission) AllRuleIDs(ctx context.Context, ruleStatus *uint8) ([]uint, error) {
	var scopes []func(*gorm.Statement)
	if ruleStatus != nil {
		s := *ruleStatus // 先捕获值
		scopes = append(scopes, func(stmt *gorm.Statement) {
			stmt.Where("status = ?", s)
		})
	}

	rules, err := gorm.G[model.AdminRule](database.DB()).Scopes(scopes...).Select("id").Find(ctx)
	if err != nil {
		return nil, err
	}

	ids := make([]uint, len(rules))
	for i, rule := range rules {
		ids[i] = rule.ID
	}

	return ids, nil
}

// BuildCheckPath 从 fullPath 获取权限节点名称
// 去掉 admin 路径前缀，去掉 params（以 ":" 开头的路径段），然后以 "/" 连接剩余部分
func BuildCheckPath(fullPath string) string {
	path := strings.TrimPrefix(fullPath, config.Get().Server.AdminBaseRoutePath+"/")
	parts := strings.Split(path, "/")
	filtered := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasPrefix(p, ":") {
			break
		}
		if p != "" {
			filtered = append(filtered, p)
		}
	}
	return strings.Join(filtered, "/")
}

// GetVisibleGroupIDs 返回管理员可见的分组 ID
// 超管可见全部分组；非超管仅可见其规则子集分组
func (p *Permission) GetVisibleGroupIDs(ctx context.Context, adminID uint, ruleStatus *uint8) ([]uint, error) {
	super, err := p.IsSuperAdmin(ctx, adminID)
	if err != nil {
		return nil, err
	}

	ownedIDs, err := p.GetRuleIds(ctx, adminID, ruleStatus)
	if err != nil {
		return nil, err
	}
	if len(ownedIDs) == 0 {
		return nil, nil
	}

	ownedSet := make(map[uint]struct{}, len(ownedIDs))
	for _, id := range ownedIDs {
		ownedSet[id] = struct{}{}
	}

	all, err := gorm.G[model.AdminGroup](database.DB()).Find(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]uint, 0, len(all))
	for _, g := range all {
		if super {
			result = append(result, g.ID)
			continue
		}

		// 超管级分组，非超管一律不可见
		if g.Rules == nil || strings.Contains(*g.Rules, "*") {
			continue
		}

		ruleIDs, err := parseGroupRuleIDs(*g.Rules)
		if err != nil {
			// 无法解析视为不可见
			continue
		}

		subset := true
		for _, id := range ruleIDs {
			if _, ok := ownedSet[id]; !ok {
				subset = false
				break
			}
		}
		if subset {
			result = append(result, g.ID)
		}
	}
	return result, nil
}

// GetDataLimitAdminIDs 返回数据权限（auth 模式）可见的管理员 ID 集合：
// 自身 + 所属分组及其所有下级分组（沿 AdminGroup.Pid 树）下的管理员。
// 超管返回 (nil, nil)，由调用方视为「不限制」。
func (p *Permission) GetDataLimitAdminIDs(ctx context.Context, adminID uint) ([]uint, error) {
	super, err := p.IsSuperAdmin(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if super {
		return nil, nil
	}

	groups, err := p.GetGroups(ctx, adminID)
	if err != nil {
		return nil, err
	}

	// 加载全部分组，构建 pid -> 子分组 ID 映射
	all, err := gorm.G[model.AdminGroup](database.DB()).Find(ctx)
	if err != nil {
		return nil, err
	}
	childrenByPid := make(map[uint][]uint, len(all))
	for _, g := range all {
		var pid uint
		if g.Pid != nil {
			pid = *g.Pid
		}
		childrenByPid[pid] = append(childrenByPid[pid], g.ID)
	}

	// BFS 收集自身所属分组及全部下级分组 ID（去重）
	groupIDSet := make(map[uint]struct{})
	queue := make([]uint, 0, len(groups))
	for _, g := range groups {
		queue = append(queue, g.ID)
	}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if _, ok := groupIDSet[id]; ok {
			continue
		}
		groupIDSet[id] = struct{}{}
		queue = append(queue, childrenByPid[id]...)
	}

	groupIDs := make([]uint, 0, len(groupIDSet))
	for id := range groupIDSet {
		groupIDs = append(groupIDs, id)
	}

	// 查询这些分组下的管理员 UID
	idSet := map[uint]struct{}{adminID: {}}
	if len(groupIDs) > 0 {
		accesses, err := gorm.G[model.AdminGroupAccess](database.DB()).
			Where("group_id IN ?", groupIDs).Find(ctx)
		if err != nil {
			return nil, err
		}
		for _, a := range accesses {
			idSet[a.UID] = struct{}{}
		}
	}

	result := make([]uint, 0, len(idSet))
	for id := range idSet {
		result = append(result, id)
	}
	return result, nil
}

// parseGroupRuleIDs 解析分组 rules 字符串为规则 ID 列表，格式非法时返回错误
func parseGroupRuleIDs(rules string) ([]uint, error) {
	ids := make([]uint, 0)
	for part := range strings.SplitSeq(rules, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return nil, errors.New("invalid permission rule ID")
		}
		ids = append(ids, uint(id))
	}
	return ids, nil
}
