-- ===== 回滚：从分组授权中摘除「代理统计新」菜单及其节点 ID，再删除规则 =====
-- 与 up 同理，先对齐连接排序规则，避免用户变量与 general_ci 的 rules 列在 FIND_IN_SET / REPLACE 中混用报错
SET NAMES utf8mb4 COLLATE utf8mb4_general_ci;

-- 规则 id 为迁移期自增、随环境而变，故按 name 回查后再摘除；
-- 先给 rules 首尾补逗号再整段替换「,<id>,」为「,」，保证命中首 / 尾 / 中间任意位置的 ID
SET @agent_daily_menu_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'stats/agentdaily' LIMIT 1);
SET @agent_daily_read_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'stats/agentdaily/read' LIMIT 1);
SET @agent_daily_export_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'stats/agentdaily/export' LIMIT 1);

UPDATE `__PREFIX__admin_groups`
SET `rules` = TRIM(BOTH ',' FROM REPLACE(REPLACE(REPLACE(CONCAT(',', `rules`, ','),
        CONCAT(',', @agent_daily_export_id, ','), ','),
        CONCAT(',', @agent_daily_read_id, ','), ','),
        CONCAT(',', @agent_daily_menu_id, ','), ','))
WHERE `rules` <> '*'
  AND @agent_daily_menu_id IS NOT NULL
  AND (FIND_IN_SET(@agent_daily_menu_id, `rules`) > 0
    OR FIND_IN_SET(@agent_daily_read_id, `rules`) > 0
    OR FIND_IN_SET(@agent_daily_export_id, `rules`) > 0);

DELETE FROM `__PREFIX__admin_rules` WHERE `name` IN ('stats/agentdaily', 'stats/agentdaily/read', 'stats/agentdaily/export');
