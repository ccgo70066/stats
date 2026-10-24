-- ===== debug_log 调试日志表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__debug_log` (
    `id`         bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `title`      varchar(500) NOT NULL DEFAULT '' COMMENT '标题',
    `sub_title`  varchar(500) DEFAULT '' COMMENT '副标题',
    `content`    text COMMENT '内容',
    `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='调试日志表';
