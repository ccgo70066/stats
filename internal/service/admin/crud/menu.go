package crud

// BuiltinMenuRuleID 内置「CRUD代码生成」菜单的规则 ID
// 该菜单不入库，无对应的菜单规则记录，取 0 与库内自增主键（从 1 开始）天然不冲突
const BuiltinMenuRuleID = uint(0)

// BuiltinMenu 返回「CRUD代码生成」内置菜单数据，字段与 model.AdminRule.ToMap 对齐
//
// 该菜单不再作为菜单规则写入 admin_rules 表（迁移 000007 已从菜单管理中删除），
// 改由配置开关 crud.enabled 决定：开启时由后台初始化接口追加到菜单树根级，关闭时菜单不出现
func BuiltinMenu() map[string]any {
	return map[string]any{
		"id":         BuiltinMenuRuleID,
		"pid":        BuiltinMenuRuleID,
		"type":       "menu",
		"title":      "CRUD代码生成",
		"title_lang": map[string]string{"en": "CRUD generator"},
		"name":       "crud/crud",
		"path":       "crud/crud",
		"icon":       "lucide-code-xml",
		"open_type":  "tab",
		"url":        "",
		"component":  "/src/views/admin/crud/index.vue",
		"keepalive":  uint8(1),
		"extend":     "",
		"remark":     "",
		"weigh":      996,
		"status":     uint8(1),
		"updated_at": nil,
		"created_at": nil,
	}
}
