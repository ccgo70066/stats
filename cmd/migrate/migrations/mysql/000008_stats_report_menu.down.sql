-- ===== 回滚: 删除推广后台三报表菜单与查看/导出权限节点 =====
DELETE FROM `__PREFIX__admin_rules`
WHERE `name` IN (
    'stats/business', 'stats/business/read', 'stats/business/export',
    'stats/userreport', 'stats/userreport/read', 'stats/userreport/export',
    'stats/anchorreport', 'stats/anchorreport/read', 'stats/anchorreport/export'
);
