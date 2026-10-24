-- ===== tokens 令牌表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__tokens` (
    `token`      varchar(64) NOT NULL COMMENT '令牌',
    `type`       varchar(32) NOT NULL COMMENT '令牌类型',
    `user_id`    bigint NOT NULL COMMENT '用户ID',
    `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
    `expired_at` datetime(3) NOT NULL COMMENT '过期时间',
    PRIMARY KEY (`token`),
    KEY `idx_tokens_user_id` (`user_id`),
    KEY `idx_tokens_expired_at` (`expired_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='令牌表';

-- ===== captchas 验证码表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__captchas` (
    `key`        varchar(64) NOT NULL COMMENT '验证码查询键',
    `type`       varchar(32) NOT NULL DEFAULT '' COMMENT '验证码类型',
    `code`       varchar(255) DEFAULT NULL COMMENT '验证码值（加密后）',
    `info`       text COMMENT '验证码详细信息',
    `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
    `expired_at` datetime(3) NOT NULL COMMENT '过期时间',
    PRIMARY KEY (`key`),
    KEY `idx_captchas_expired_at` (`expired_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='验证码表';

-- ===== configs 系统配置表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__configs` (
    `id`           bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `name`         varchar(64) NOT NULL DEFAULT '' COMMENT '变量名',
    `group`        varchar(64) NOT NULL DEFAULT '' COMMENT '分组',
    `title`        varchar(64) NOT NULL DEFAULT '' COMMENT '变量标题',
    `type`         varchar(64) NOT NULL DEFAULT '' COMMENT '变量输入组件类型',
    `tip`          varchar(128) DEFAULT NULL COMMENT '变量输入提示',
    `value`        text COMMENT '变量值',
    `dict`         text COMMENT '字典数据',
    `rule`         varchar(128) DEFAULT NULL COMMENT '验证规则',
    `input_extend` varchar(255) DEFAULT NULL COMMENT '输入框扩展属性',
    `allow_del`    smallint NOT NULL DEFAULT 1 COMMENT '允许删除:0=否,1=是',
    `weigh`        bigint NOT NULL DEFAULT 0 COMMENT '权重',
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_configs_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='系统配置表';

-- ===== attachments 附件表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__attachments` (
    `id`             bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `topic`          varchar(64) NOT NULL DEFAULT '' COMMENT '主题分类',
    `user_id`        bigint NOT NULL DEFAULT 0 COMMENT '上传用户ID',
    `user_type`      varchar(64) NOT NULL DEFAULT '' COMMENT '上传用户身份类型',
    `url`            varchar(255) NOT NULL DEFAULT '' COMMENT '存储路径',
    `name`           varchar(255) NOT NULL DEFAULT '' COMMENT '原始名称',
    `size`           bigint NOT NULL DEFAULT 0 COMMENT '大小',
    `mimetype`       varchar(64) NOT NULL DEFAULT '' COMMENT 'MIME类型',
    `quote`          bigint NOT NULL DEFAULT 0 COMMENT '上传（引用）次数',
    `driver`         varchar(64) NOT NULL DEFAULT '' COMMENT '存储驱动',
    `sha1`           varchar(64) NOT NULL DEFAULT '' COMMENT 'SHA1编码',
    `created_at`     datetime(3) DEFAULT NULL COMMENT '创建时间',
    `last_upload_at` datetime(3) DEFAULT NULL COMMENT '最后上传时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_attachments_sha1` (`sha1`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='附件表';

-- ===== areas 省份地区表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__areas` (
    `id`    bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `pid`   bigint NOT NULL DEFAULT 0 COMMENT '上级ID',
    `name`  varchar(64) NOT NULL DEFAULT '' COMMENT '名称',
    `level` smallint NOT NULL DEFAULT 0 COMMENT '等级',
    `code`  varchar(32) NOT NULL DEFAULT '' COMMENT '行政区划代码',
    `zip`   varchar(32) NOT NULL DEFAULT '' COMMENT '邮编',
    PRIMARY KEY (`id`),
    KEY `idx_areas_pid` (`pid`),
    KEY `idx_areas_level` (`level`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='省份地区数据表';

-- ===== crud_logs CRUD 记录表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__crud_logs` (
    `id`         bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `name`       varchar(255) NOT NULL DEFAULT '' COMMENT '表名',
    `comment`    varchar(255) NOT NULL DEFAULT '' COMMENT '注释',
    `table`      json COMMENT '数据表数据',
    `fields`     json COMMENT '字段数据',
    `sql`        text COMMENT '执行的SQL',
    `status`     varchar(64) NOT NULL DEFAULT '' COMMENT '状态:deleted=已删除,succeeded=成功,failed=失败,generating=生成中',
    `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='CRUD 记录表';

-- ===== samples CRUD 样品表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__samples` (
    `id`         bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `image`      varchar(255) NOT NULL DEFAULT '' COMMENT '图片',
    `checkbox`   json COMMENT '复选框:opt0=选项一,opt1=选项二',
    `string`     varchar(255) NOT NULL DEFAULT '' COMMENT '字符串',
    `select`     varchar(64) NOT NULL DEFAULT 'opt0' COMMENT '下拉框:opt0=选项一,opt1=选项二',
    `datetime`   datetime(3) DEFAULT NULL COMMENT '时间日期',
    `weigh`      bigint DEFAULT NULL COMMENT '权重',
    `remark`     text COMMENT '备注',
    `status`     tinyint(1) NOT NULL DEFAULT 1 COMMENT '状态',
    `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='CRUD样品';
