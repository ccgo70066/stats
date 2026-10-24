CREATE TABLE IF NOT EXISTS `__PREFIX__admins` (
    `id`            bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `username`      varchar(64) NOT NULL DEFAULT '' COMMENT '用户名',
    `nickname`      varchar(64) NOT NULL DEFAULT '' COMMENT '昵称',
    `avatar`        varchar(255) DEFAULT NULL COMMENT '头像',
    `email`         varchar(128) DEFAULT NULL COMMENT '邮箱',
    `mobile`        varchar(16) DEFAULT NULL COMMENT '手机号',
    `login_failure` bigint NOT NULL DEFAULT 0 COMMENT '连续登录失败次数',
    `last_login_at` datetime(3) DEFAULT NULL COMMENT '上次登录时间',
    `last_login_ip` varchar(64) DEFAULT NULL COMMENT '上次登录IP',
    `password`      varchar(255) NOT NULL DEFAULT '' COMMENT '密码',
    `bio`           varchar(255) DEFAULT NULL COMMENT '个人简介',
    `status`        varchar(64) NOT NULL DEFAULT 'enable' COMMENT '状态:enable=启用,disable=禁用',
    `updated_at`    datetime(3) DEFAULT NULL COMMENT '更新时间',
    `created_at`    datetime(3) DEFAULT NULL COMMENT '创建时间',
    `deleted_at`    datetime(3) DEFAULT NULL COMMENT '删除时间',
    PRIMARY KEY (`id`),
    KEY `idx_admins_deleted_at` (`deleted_at`),
    UNIQUE KEY `idx_admins_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='管理员表';

-- ===== admin_rules 菜单和权限规则表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__admin_rules` (
    `id`         bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `pid`        bigint DEFAULT NULL COMMENT '上级规则',
    `type`       varchar(64) NOT NULL DEFAULT '' COMMENT '规则类型:dir=规则目录,menu=菜单项,node=权限节点',
    `title`      varchar(64) NOT NULL DEFAULT '' COMMENT '规则标题',
    `name`       varchar(64) NOT NULL DEFAULT '' COMMENT '规则名称',
    `path`       varchar(255) DEFAULT NULL COMMENT '菜单路由路径',
    `icon`       varchar(64) DEFAULT NULL COMMENT '菜单图标',
    `open_type`  varchar(64) DEFAULT NULL COMMENT '菜单打开方式:tab=选项卡,link=链接,iframe=Iframe',
    `url`        varchar(255) DEFAULT NULL COMMENT '菜单URL',
    `component`  varchar(255) DEFAULT NULL COMMENT '菜单组件路径',
    `keepalive`  smallint DEFAULT 0 COMMENT '缓存:0=关闭,1=开启',
    `extend`     varchar(64) DEFAULT NULL COMMENT '扩展属性:add_route_only=只添加为路由,add_menu_only=只添加为菜单',
    `remark`     varchar(255) DEFAULT NULL COMMENT '备注',
    `weigh`      bigint DEFAULT 0 COMMENT '权重',
    `status`     smallint NOT NULL DEFAULT 1 COMMENT '状态:0=禁用,1=启用',
    `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
    `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
    PRIMARY KEY (`id`),
    KEY `idx_admin_rules_pid` (`pid`),
    UNIQUE KEY `idx_admin_rules_name` (`name`),
    KEY `idx_admin_rules_path` (`path`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='菜单和权限规则表';

-- ===== admin_groups 管理员分组表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__admin_groups` (
    `id`         bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `pid`        bigint DEFAULT NULL COMMENT '上级分组',
    `name`       varchar(64) NOT NULL DEFAULT '' COMMENT '组名',
    `rules`      text COMMENT '权限规则ID集',
    `status`     smallint NOT NULL DEFAULT 1 COMMENT '状态:0=禁用,1=启用',
    `updated_at` datetime(3) DEFAULT NULL COMMENT '更新时间',
    `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='管理员角色组表';

-- ===== admin_group_access 管理员分组映射表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__admin_group_access` (
    `uid`      bigint NOT NULL COMMENT '管理员ID',
    `group_id` bigint NOT NULL COMMENT '分组ID',
    PRIMARY KEY (`uid`, `group_id`),
    KEY `idx_admin_group_access_group_id` (`group_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='管理员分组映射表';

-- ===== admin_logs 管理员日志表 =====
CREATE TABLE IF NOT EXISTS `__PREFIX__admin_logs` (
    `id`         bigint NOT NULL AUTO_INCREMENT COMMENT 'ID',
    `admin_id`   bigint NOT NULL DEFAULT 0 COMMENT '管理员ID',
    `username`   varchar(64) NOT NULL DEFAULT '' COMMENT '管理员用户名',
    `url`        varchar(1500) NOT NULL DEFAULT '' COMMENT '操作URL',
    `title`      varchar(64) NOT NULL DEFAULT '' COMMENT '日志标题',
    `data`       text COMMENT '请求数据',
    `ip`         varchar(64) NOT NULL DEFAULT '' COMMENT 'IP',
    `user_agent` varchar(255) NOT NULL DEFAULT '' COMMENT 'User Agent',
    `created_at` datetime(3) DEFAULT NULL COMMENT '创建时间',
    PRIMARY KEY (`id`),
    KEY `idx_admin_logs_admin_id` (`admin_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='管理员日志表';
