-- ===== 主播统计功能下线：删除其菜单与查看/导出权限节点 =====
DELETE FROM `__PREFIX__admin_rules`
WHERE `name` IN (
    'stats/anchorreport', 'stats/anchorreport/read', 'stats/anchorreport/export'
);
