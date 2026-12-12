-- ===== 修正推广后台报表菜单 icon =====
-- 原 lucide-calendar-chart / lucide-user-chart 非有效图标名（渲染空白），改用其它菜单已验证可用的图标
UPDATE `__PREFIX__admin_rules` SET `icon` = 'lucide-chart-pie' WHERE `name` = 'stats/business';
UPDATE `__PREFIX__admin_rules` SET `icon` = 'lucide-users'     WHERE `name` = 'stats/userreport';
