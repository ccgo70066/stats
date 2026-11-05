-- ===== 「CRUD代码生成」菜单退出菜单规则表（菜单管理），改由配置开关 crud.enabled 控制显示 =====
-- 菜单与其权限节点一并删除；角色组 rules 中残留的历史 ID 已无对应规则行，校验时自然失效
DELETE FROM `__PREFIX__admin_rules`
WHERE `name` IN ('crud/crud', 'crud/crud/read', 'crud/crud/create', 'crud/crud/delete');
