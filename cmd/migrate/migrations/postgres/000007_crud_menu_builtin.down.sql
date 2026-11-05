-- ===== 回滚: 恢复种子数据中的「CRUD代码生成」菜单与权限节点（含多语言标题） =====
INSERT INTO "__PREFIX__admin_rules" ("id", "pid", "type", "title", "name", "path", "icon", "open_type", "url", "component", "keepalive", "extend", "remark", "weigh", "status", "title_lang", "updated_at", "created_at") VALUES
    (33, NULL, 'menu', 'CRUD代码生成', 'crud/crud',        'crud/crud',     'lucide-code-xml', 'tab', '', '/src/views/admin/crud/index.vue', 1, '', '', 996, 1, '{"en":"CRUD generator"}', NOW(), NOW()),
    (34, 33,   'node', '查看',         'crud/crud/read',   '',              '',                '',    '', '',                              1, '', '', 0,   1, '{"en":"Read"}',             NOW(), NOW()),
    (35, 33,   'node', '创建',         'crud/crud/create', '',              '',                '',    '', '',                              1, '', '', 0,   1, '{"en":"Create"}',           NOW(), NOW()),
    (36, 33,   'node', '删除',         'crud/crud/delete', '',              '',                '',    '', '',                              1, '', '', 0,   1, '{"en":"Delete"}',           NOW(), NOW())
ON CONFLICT DO NOTHING;

-- 显式插入主键后回写序列，避免后续新增规则主键冲突
SELECT setval('__PREFIX__admin_rules_id_seq', (SELECT COALESCE(MAX("id"), 1) FROM "__PREFIX__admin_rules"));
