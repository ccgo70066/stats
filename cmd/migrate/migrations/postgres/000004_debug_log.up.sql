-- ===== debug_log 调试日志表 =====
CREATE TABLE IF NOT EXISTS "__PREFIX__debug_log" (
    "id"         bigserial PRIMARY KEY,
    "title"      varchar(500) NOT NULL DEFAULT '',
    "sub_title"  varchar(500) DEFAULT '',
    "content"    text,
    "created_at" timestamptz DEFAULT NULL
);
COMMENT ON TABLE "__PREFIX__debug_log" IS '调试日志表';
COMMENT ON COLUMN "__PREFIX__debug_log"."id" IS 'ID';
COMMENT ON COLUMN "__PREFIX__debug_log"."title" IS '标题';
COMMENT ON COLUMN "__PREFIX__debug_log"."sub_title" IS '副标题';
COMMENT ON COLUMN "__PREFIX__debug_log"."content" IS '内容';
COMMENT ON COLUMN "__PREFIX__debug_log"."created_at" IS '创建时间';
