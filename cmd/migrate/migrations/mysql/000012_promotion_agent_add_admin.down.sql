-- ===== 回滚：promotion_agent 移除「添加管理员」字段 =====
ALTER TABLE `__PREFIX__promotion_agent` DROP COLUMN `add_admin_id`;
