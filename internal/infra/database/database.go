package database

import (
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
	"gorm.io/plugin/dbresolver"
)

var db *gorm.DB

// Extra 额外数据库实例集合，键为配置中 database.extra 的条目名
var Extra map[string]*gorm.DB

// 初始化数据库连接
func Init() error {
	cfg := config.Get().Database
	active := cfg.Active()

	// 自定义 GORM logger: 忽略 ErrRecordNotFound 日志（仅日志层，程序行为不变）
	// 日志级别由 database.log_level 控制，info 时打印全部 SQL，默认 warn（仅慢查询与错误）
	newLogger := logger.New(
		log.New(os.Stdout, "", log.LstdFlags),
		logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  parseGormLogLevel(cfg.LogLevel),
			IgnoreRecordNotFoundError: true,
			Colorful:                  gin.Mode() == gin.DebugMode,
		},
	)

	gormCfg := &gorm.Config{Logger: newLogger}
	if cfg.Prefix != "" {
		gormCfg.NamingStrategy = schema.NamingStrategy{
			TablePrefix: cfg.Prefix,
		}
	}

	var err error
	writeDialector, err := buildDialector(cfg.Type, active.Write)
	if err != nil {
		return err
	}
	db, err = gorm.Open(writeDialector, gormCfg)
	if err != nil {
		return fmt.Errorf("connect write database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get sql.DB: %w", err)
	}

	// 连接池配置
	sqlDB.SetMaxOpenConns(active.Write.MaxOpenConns)
	sqlDB.SetMaxIdleConns(active.Write.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(active.Write.ConnMaxLifetime) * time.Second)

	// 配置读写分离
	if active.Read.Enabled {
		readDialector, err := buildDialector(cfg.Type, active.Read.DatabaseSource)
		if err != nil {
			return err
		}
		resolver := dbresolver.Register(dbresolver.Config{
			Replicas: []gorm.Dialector{readDialector},
		})
		resolver.SetMaxOpenConns(active.Read.MaxOpenConns)
		resolver.SetMaxIdleConns(active.Read.MaxIdleConns)
		resolver.SetConnMaxLifetime(time.Duration(active.Read.ConnMaxLifetime) * time.Second)

		if err := db.Use(resolver); err != nil {
			return fmt.Errorf("configure read database: %w", err)
		}
	}

	// 连接额外数据库（如额外的 MySQL 业务库）
	// host 或 dbname 为空的条目视为占位配置直接跳过，其余条目连接失败即中止启动
	Extra = make(map[string]*gorm.DB, len(cfg.Extra))
	for name, src := range cfg.Extra {
		if strings.TrimSpace(src.Host) == "" || strings.TrimSpace(src.DBName) == "" {
			continue
		}

		dialector, err := buildDialector(src.TypeOrMySQL(), src.DatabaseSource)
		if err != nil {
			return fmt.Errorf("extra database %q: %w", name, err)
		}

		// 额外库不继承主库表前缀，模型可通过 TableName 或列 tag 自定义表名
		extraDB, err := gorm.Open(dialector, &gorm.Config{Logger: newLogger})
		if err != nil {
			return fmt.Errorf("connect extra database %q: %w", name, err)
		}

		sqlExtra, err := extraDB.DB()
		if err != nil {
			return fmt.Errorf("get extra sql.DB %q: %w", name, err)
		}
		sqlExtra.SetMaxOpenConns(src.MaxOpenConns)
		sqlExtra.SetMaxIdleConns(src.MaxIdleConns)
		sqlExtra.SetConnMaxLifetime(time.Duration(src.ConnMaxLifetime) * time.Second)

		Extra[name] = extraDB
	}

	return nil
}

// ExtraDB 返回指定名称的额外数据库实例，未初始化或不存在时返回 nil
func ExtraDB(name string) *gorm.DB {
	return Extra[name]
}

// 返回全局数据库实例
func DB() *gorm.DB {
	return db
}

// parseGormLogLevel 将配置的 SQL 日志级别字符串映射为 GORM logger 级别
// 为空或无法识别时返回 logger.Warn，与历史默认行为保持一致
func parseGormLogLevel(level string) logger.LogLevel {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "silent":
		return logger.Silent
	case "error":
		return logger.Error
	case "info":
		return logger.Info
	default:
		return logger.Warn
	}
}

// 将 *gorm.DB 注入 gin.Context，绑定当前请求的 context
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("db", DB().WithContext(c.Request.Context()))
		c.Next()
	}
}

// 从 gin.Context 中获取带请求上下文的 *gorm.DB
func FromContext(c *gin.Context) *gorm.DB {
	return c.MustGet("db").(*gorm.DB)
}

// 根据数据库类型构建对应的 GORM Dialector
func buildDialector(dbType string, src config.DatabaseSource) (gorm.Dialector, error) {
	switch strings.ToLower(strings.TrimSpace(dbType)) {
	case "mysql":
		return mysql.Open(buildMySQLDSN(src)), nil
	case "postgres", "postgresql", "":
		return postgres.Open(buildPostgresDSN(src)), nil
	default:
		return nil, fmt.Errorf("unsupported database type: %s", dbType)
	}
}

// 根据配置构建 PostgreSQL DSN
func buildPostgresDSN(src config.DatabaseSource) string {
	// 密码为空时省略 password 键
	// 非空时按 libpq 规则转义并单引号包裹，兼容密码含空格、引号等特殊字符
	password := ""
	if src.Password != "" {
		escaped := strings.ReplaceAll(src.Password, "\\", "\\\\")
		escaped = strings.ReplaceAll(escaped, "'", "\\'")
		password = fmt.Sprintf(" password='%s'", escaped)
	}

	return fmt.Sprintf("host=%s user=%s%s dbname=%s port=%d sslmode=%s TimeZone=%s",
		src.Host, src.User, password, src.DBName, src.Port, src.SSLMode, config.Get().App.Timezone,
	)
}

// 根据配置构建 MySQL DSN
func buildMySQLDSN(src config.DatabaseSource) string {
	// loc 需要 URL 转义（时区名如 Asia/Shanghai 含 `/`）
	loc := url.QueryEscape(config.Get().App.Timezone)

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=%s",
		src.User, src.Password, src.Host, src.Port, src.DBName, loc,
	)

	// sslmode 映射到 MySQL 的 tls 参数（为空或 disable 时不启用 TLS）
	switch strings.ToLower(src.SSLMode) {
	case "", "disable", "disabled":
	default:
		dsn += "&tls=" + url.QueryEscape(src.SSLMode)
	}

	return dsn
}
