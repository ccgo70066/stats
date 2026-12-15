-- ===== 回滚: 恢复主播统计菜单与查看/导出权限节点 =====
INSERT IGNORE INTO `__PREFIX__admin_rules` (`id`, `pid`, `type`, `title`, `title_lang`, `name`, `path`, `icon`, `open_type`, `url`, `component`, `keepalive`, `extend`, `remark`, `weigh`, `status`, `updated_at`, `created_at`) VALUES
    (266, 0,   'menu', '主播统计', '{"en": "Anchor Report", "zh-cn": "主播统计"}',  'stats/anchorreport',        'stats/anchorreport', 'lucide-mic-vocal', 'tab', '', '/src/views/admin/stats/anchorreport/index.vue', 1, '', '', 99993, 1, NOW(), NOW()),
    (267, 266, 'node', '查看',     '{"en": "Read", "zh-cn": "查看"}',               'stats/anchorreport/read',   '', '', '',  '', '', 1, '', '', 0, 1, NOW(), NOW()),
    (268, 266, 'node', '导出',     '{"en": "Export", "zh-cn": "导出"}',             'stats/anchorreport/export', '', '', '',  '', '', 1, '', '', 0, 1, NOW(), NOW());
