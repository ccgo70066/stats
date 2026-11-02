-- ===== admins 新增 Google Authenticator 双重认证字段（密钥为空即未绑定）+ 重置绑定权限节点 =====
ALTER TABLE "__PREFIX__admins" ADD COLUMN IF NOT EXISTS "totp_secret" varchar(64) NOT NULL DEFAULT '';
COMMENT ON COLUMN "__PREFIX__admins"."totp_secret" IS 'Google验证器密钥,为空表示未绑定验证器';

-- 管理员管理新增「重置Google验证器绑定」权限节点
INSERT INTO "__PREFIX__admin_rules" ("id", "pid", "type", "title", "name", "path", "icon", "open_type", "url", "component", "keepalive", "extend", "remark", "weigh", "status", "title_lang", "updated_at", "created_at")
VALUES (52, 9, 'node', '重置Google验证器', 'auth/admin/reset_2fa', '', '', '', '', '', 1, '', '', 0, 1, '{"en":"Reset 2FA binding"}'::jsonb, NOW(), NOW())
ON CONFLICT DO NOTHING;

-- 超级管理组 rules 为通配 '*' 天然覆盖; 已授权「添加管理员」(节点11)的显式规则组自动追加新节点
UPDATE "__PREFIX__admin_groups"
SET "rules" = COALESCE(NULLIF("rules", ''), '0') || ',52'
WHERE "rules" <> '*'
  AND (',' || "rules" || ',') LIKE '%,11,%';
