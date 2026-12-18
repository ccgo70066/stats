-- ===== 新增「代理统计新」菜单（复刻运营后台统计 v6 代理统计，只读列表 + CSV 导出） =====
-- 对齐连接排序规则与表列（utf8mb4_general_ci）一致：用户变量默认按连接排序规则（MySQL8 为
-- utf8mb4_0900_ai_ci）参与 FIND_IN_SET，与 general_ci 的 rules 列混合会报 Illegal mix of collations
SET NAMES utf8mb4 COLLATE utf8mb4_general_ci;

-- id 缺省自增，不与运行时代码生成器创建的规则撞号；name 列唯一索引 + INSERT IGNORE 保证重复执行幂等
INSERT IGNORE INTO `__PREFIX__admin_rules`
    (`pid`, `type`, `title`, `title_lang`, `name`, `path`, `icon`, `open_type`, `url`, `component`, `keepalive`, `extend`, `remark`, `weigh`, `status`, `updated_at`, `created_at`)
VALUES
    (0, 'menu', '代理统计新', JSON_OBJECT('en', 'Agent Daily', 'zh-cn', '代理统计新'), 'stats/agentdaily', 'stats/agentdaily',
     'lucide-chart-column-stacked', 'tab', '', '/src/views/admin/stats/agentdaily/index.vue', 1, '', '', 99993, 1, NOW(), NOW());

SET @agent_daily_menu_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'stats/agentdaily' LIMIT 1);

-- 权限节点：列表接口按 stats/agentdaily/read 校验，导出接口按 stats/agentdaily/export 校验
INSERT IGNORE INTO `__PREFIX__admin_rules`
    (`pid`, `type`, `title`, `title_lang`, `name`, `path`, `icon`, `open_type`, `url`, `component`, `keepalive`, `extend`, `remark`, `weigh`, `status`, `updated_at`, `created_at`)
SELECT @agent_daily_menu_id, 'node', '查看', JSON_OBJECT('en', 'Read'), 'stats/agentdaily/read', '', '', '', '', '', 1, '', '', 0, 1, NOW(), NOW()
FROM (SELECT 1) AS `guard`
WHERE @agent_daily_menu_id IS NOT NULL;

INSERT IGNORE INTO `__PREFIX__admin_rules`
    (`pid`, `type`, `title`, `title_lang`, `name`, `path`, `icon`, `open_type`, `url`, `component`, `keepalive`, `extend`, `remark`, `weigh`, `status`, `updated_at`, `created_at`)
SELECT @agent_daily_menu_id, 'node', '导出', JSON_OBJECT('en', 'Export'), 'stats/agentdaily/export', '', '', '', '', '', 1, '', '', 0, 1, NOW(), NOW()
FROM (SELECT 1) AS `guard`
WHERE @agent_daily_menu_id IS NOT NULL;

SET @agent_daily_read_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'stats/agentdaily/read' LIMIT 1);
SET @agent_daily_export_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'stats/agentdaily/export' LIMIT 1);

-- 超管组 rules 为通配 '*' 天然覆盖；显式授权口径：已持有「代理统计」菜单的分组同步看到本页（两页同口径，便于对照切换），
-- 末条件跳过已追加过的分组，保证重复执行不产生重复 ID
SET @agent_menu_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'stats/agent' LIMIT 1);

UPDATE `__PREFIX__admin_groups`
SET `rules` = CONCAT(IFNULL(NULLIF(`rules`, ''), '0'), ',', @agent_daily_menu_id, ',', @agent_daily_read_id, ',', @agent_daily_export_id)
WHERE `rules` <> '*'
  AND @agent_menu_id IS NOT NULL
  AND FIND_IN_SET(@agent_menu_id, `rules`) > 0
  AND FIND_IN_SET(@agent_daily_menu_id, `rules`) = 0;
