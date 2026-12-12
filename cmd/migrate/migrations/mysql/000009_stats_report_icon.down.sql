-- ===== 回滚: 恢复推广后台报表菜单原 icon =====
UPDATE `__PREFIX__admin_rules` SET `icon` = 'lucide-calendar-chart' WHERE `name` = 'stats/business';
UPDATE `__PREFIX__admin_rules` SET `icon` = 'lucide-user-chart'     WHERE `name` = 'stats/userreport';
