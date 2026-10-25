-- ===== 回滚: admin_rules 移除多语言标题字段 title_lang =====
ALTER TABLE "__PREFIX__admin_rules" DROP COLUMN IF EXISTS "title_lang";
