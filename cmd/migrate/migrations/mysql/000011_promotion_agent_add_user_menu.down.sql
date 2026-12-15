-- ===== 回滚：从分组授权中摘除「添加代理」节点 ID，再删除该权限节点 =====
-- 与 up 同理，先对齐连接排序规则，避免用户变量与 general_ci 的 rules 列在 FIND_IN_SET / REPLACE 中混用报错
SET NAMES utf8mb4 COLLATE utf8mb4_general_ci;

-- 节点 id 为迁移期自增、随环境而变，故按 name 回查后再摘除；
-- 先给 rules 首尾补逗号再整段替换「,<id>,」为「,」，保证命中首 / 尾 / 中间任意位置的 ID
SET @add_user_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'promotion/agent/add_user' LIMIT 1);

UPDATE `__PREFIX__admin_groups`
SET `rules` = TRIM(BOTH ',' FROM REPLACE(CONCAT(',', `rules`, ','), CONCAT(',', @add_user_id, ','), ','))
WHERE `rules` <> '*'
  AND @add_user_id IS NOT NULL
  AND FIND_IN_SET(@add_user_id, `rules`) > 0;

DELETE FROM `__PREFIX__admin_rules` WHERE `name` = 'promotion/agent/add_user';
