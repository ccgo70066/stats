-- ===== admin_rules 新增多语言标题字段 title_lang =====
ALTER TABLE "__PREFIX__admin_rules" ADD COLUMN IF NOT EXISTS "title_lang" jsonb;
COMMENT ON COLUMN "__PREFIX__admin_rules"."title_lang" IS '规则标题多语言(JSON,如{"en":"Dashboard"})';

-- 回填内置菜单规则的英文标题
UPDATE "__PREFIX__admin_rules" SET "title_lang" = jsonb_build_object('en', t.en_title)
FROM (VALUES
    ('控制台', 'Dashboard'),
    ('权限管理', 'Permission'),
    ('角色组管理', 'Role group'),
    ('管理员管理', 'Administrator'),
    ('菜单规则管理', 'Menu rule'),
    ('管理员日志管理', 'Administrator log'),
    ('常规管理', 'Routine'),
    ('系统配置', 'System config'),
    ('附件管理', 'Attachment'),
    ('个人资料', 'Profile'),
    ('CRUD代码生成', 'CRUD generator'),
    ('查看', 'Read'),
    ('添加', 'Create'),
    ('创建', 'Create'),
    ('更新', 'Update'),
    ('删除', 'Delete'),
    ('排序', 'Sort')
) AS t(zh_title, en_title)
WHERE "__PREFIX__admin_rules"."title" = t.zh_title;
