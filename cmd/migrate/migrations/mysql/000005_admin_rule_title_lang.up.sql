-- ===== admin_rules 新增多语言标题字段 title_lang =====
ALTER TABLE `__PREFIX__admin_rules` ADD COLUMN `title_lang` json DEFAULT NULL COMMENT '规则标题多语言(JSON,如{"en":"Dashboard"})';

-- 回填内置菜单规则的英文标题
UPDATE `__PREFIX__admin_rules` SET `title_lang` = JSON_OBJECT('en', CASE `title`
    WHEN '控制台' THEN 'Dashboard'
    WHEN '权限管理' THEN 'Permission'
    WHEN '角色组管理' THEN 'Role group'
    WHEN '管理员管理' THEN 'Administrator'
    WHEN '菜单规则管理' THEN 'Menu rule'
    WHEN '管理员日志管理' THEN 'Administrator log'
    WHEN '常规管理' THEN 'Routine'
    WHEN '系统配置' THEN 'System config'
    WHEN '附件管理' THEN 'Attachment'
    WHEN '个人资料' THEN 'Profile'
    WHEN 'CRUD代码生成' THEN 'CRUD generator'
    WHEN '查看' THEN 'Read'
    WHEN '添加' THEN 'Create'
    WHEN '创建' THEN 'Create'
    WHEN '更新' THEN 'Update'
    WHEN '删除' THEN 'Delete'
    WHEN '排序' THEN 'Sort'
END)
WHERE `title` IN (
    '控制台', '权限管理', '角色组管理', '管理员管理', '菜单规则管理', '管理员日志管理',
    '常规管理', '系统配置', '附件管理', '个人资料', 'CRUD代码生成',
    '查看', '添加', '创建', '更新', '删除', '排序'
);
