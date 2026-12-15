-- ===== promotion_agent 新增「添加管理员」字段：记录执行「添加代理」操作的管理员 ID =====
ALTER TABLE `__PREFIX__promotion_agent` ADD COLUMN `add_admin_id` bigint NOT NULL DEFAULT 0 COMMENT '添加管理员' AFTER `status`;
