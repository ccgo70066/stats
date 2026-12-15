-- ===== 代理管理新增「添加代理」权限节点，并授权给已持有代理管理菜单的显式分组 =====
-- 对齐连接排序规则与表列（utf8mb4_general_ci）一致：用户变量默认按连接排序规则（MySQL8 为
-- utf8mb4_0900_ai_ci）参与 FIND_IN_SET，与 general_ci 的 rules 列混合会报 Illegal mix of collations
SET NAMES utf8mb4 COLLATE utf8mb4_general_ci;

-- 代理管理菜单由后台运行时创建、主键随环境而变，故按 name 取会话变量定位；
-- 环境不存在该菜单时 WHERE 守卫使插入整体跳过，避免挂到 NULL 父级
SET @agent_menu_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'promotion/agent' LIMIT 1);

-- name 列唯一索引 + INSERT IGNORE 保证重复执行幂等；id 缺省自增，不与环境创建的规则撞号
INSERT IGNORE INTO `__PREFIX__admin_rules`
    (`pid`, `type`, `title`, `title_lang`, `name`, `path`, `icon`, `open_type`, `url`, `component`, `keepalive`, `extend`, `remark`, `weigh`, `status`, `updated_at`, `created_at`)
SELECT @agent_menu_id, 'node', '添加代理', JSON_OBJECT('en', 'Add agent'), 'promotion/agent/add_user',
       '', '', '', '', '', 1, '', '', 0, 1, NOW(), NOW()
FROM (SELECT 1) AS `guard`
WHERE @agent_menu_id IS NOT NULL;

SET @add_user_id := (SELECT `id` FROM `__PREFIX__admin_rules` WHERE `name` = 'promotion/agent/add_user' LIMIT 1);

-- 超管组 rules 为通配 '*' 天然覆盖；显式授权口径：rules 已含代理管理菜单 ID 的分组（可见列表页即获授权），
-- 末条件跳过已追加过的分组，保证重复执行不产生重复 ID
UPDATE `__PREFIX__admin_groups`
SET `rules` = CONCAT(IFNULL(NULLIF(`rules`, ''), '0'), ',', @add_user_id)
WHERE `rules` <> '*'
  AND @add_user_id IS NOT NULL
  AND FIND_IN_SET(@agent_menu_id, `rules`) > 0
  AND FIND_IN_SET(@add_user_id, `rules`) = 0;
