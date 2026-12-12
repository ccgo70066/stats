-- ===== 推广后台三报表菜单：经营日报 / 用户统计 / 主播统计（只读列表 + CSV 导出） =====
-- INSERT IGNORE: 兼容重复执行（主键或唯一索引冲突时跳过）
INSERT IGNORE INTO `__PREFIX__admin_rules` (`id`, `pid`, `type`, `title`, `title_lang`, `name`, `path`, `icon`, `open_type`, `url`, `component`, `keepalive`, `extend`, `remark`, `weigh`, `status`, `updated_at`, `created_at`) VALUES
    (260, 0,   'menu', '经营日报', '{"en": "Business Daily", "zh-cn": "经营日报"}', 'stats/business',    'stats/business',    'lucide-calendar-chart', 'tab', '', '/src/views/admin/stats/business/index.vue',    1, '', '', 99995, 1, NOW(), NOW()),
    (261, 260, 'node', '查看',     '{"en": "Read", "zh-cn": "查看"}',               'stats/business/read',    '', '', '', '', '',                       1, '', '', 0,     1, NOW(), NOW()),
    (262, 260, 'node', '导出',     '{"en": "Export", "zh-cn": "导出"}',             'stats/business/export',  '', '', '', '', '',                       1, '', '', 0,     1, NOW(), NOW()),
    (263, 0,   'menu', '用户统计', '{"en": "User Report", "zh-cn": "用户统计"}',    'stats/userreport',  'stats/userreport',  'lucide-user-chart',     'tab', '', '/src/views/admin/stats/userreport/index.vue',  1, '', '', 99994, 1, NOW(), NOW()),
    (264, 263, 'node', '查看',     '{"en": "Read", "zh-cn": "查看"}',               'stats/userreport/read',  '', '', '', '', '',                       1, '', '', 0,     1, NOW(), NOW()),
    (265, 263, 'node', '导出',     '{"en": "Export", "zh-cn": "导出"}',             'stats/userreport/export','', '', '', '', '',                       1, '', '', 0,     1, NOW(), NOW()),
    (266, 0,   'menu', '主播统计', '{"en": "Anchor Report", "zh-cn": "主播统计"}',  'stats/anchorreport','stats/anchorreport','lucide-mic-vocal',      'tab', '', '/src/views/admin/stats/anchorreport/index.vue',1, '', '', 99993, 1, NOW(), NOW()),
    (267, 266, 'node', '查看',     '{"en": "Read", "zh-cn": "查看"}',               'stats/anchorreport/read',  '', '', '', '', '',                       1, '', '', 0,     1, NOW(), NOW()),
    (268, 266, 'node', '导出',     '{"en": "Export", "zh-cn": "导出"}',             'stats/anchorreport/export','', '', '', '', '',                       1, '', '', 0,     1, NOW(), NOW());
