-- ===== 回滚: 移除 admins 双重认证字段与重置绑定权限节点 =====
ALTER TABLE "__PREFIX__admins" DROP COLUMN IF EXISTS "totp_secret";

DELETE FROM "__PREFIX__admin_rules" WHERE "name" = 'auth/admin/reset_2fa';
