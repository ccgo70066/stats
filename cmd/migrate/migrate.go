package migrate

import (
	"embed"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/mysql"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/spf13/cobra"
)

//go:embed migrations
var migrationFS embed.FS

// NewCommand 返回数据库迁移命令组
func NewCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "migrate",
		Short:         "数据库迁移工具，基于 golang-migrate",
		Long:          "基于 golang-migrate 的数据库迁移工具，支持 up / down / status / version / drop / force / create 子命令",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if err := config.Init(); err != nil {
				return fmt.Errorf("initialize config: %w", err)
			}
			loc, err := time.LoadLocation(config.Get().App.Timezone)
			if err != nil {
				return fmt.Errorf("load timezone: %w", err)
			}
			time.Local = loc
			return nil
		},
	}
	root.AddCommand(upCmd(), downCmd(), statusCmd(), versionCmd(), dropCmd(), forceCmd(), createCmd())
	return root
}

// dialect 依据配置返回迁移方言目录名（postgres / mysql）
func dialect() string {
	switch strings.ToLower(strings.TrimSpace(config.Get().Database.Type)) {
	case "mysql":
		return "mysql"
	default:
		return "postgres"
	}
}

// newMigrate 基于内嵌迁移文件与项目数据库配置构造迁移实例
func newMigrate() (*migrate.Migrate, error) {
	src, err := iofs.New(migrationFS, "migrations/"+dialect())
	if err != nil {
		return nil, fmt.Errorf("load embedded migration files: %w", err)
	}

	// 将 __PREFIX__ 占位符替换为数据库表前缀
	src = &prefixDriver{
		Driver: src,
		prefix: config.Get().Database.Prefix,
	}

	m, err := migrate.NewWithSourceInstance("iofs", src, dsn())
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	return m, nil
}

// dsn 依据项目数据库写库配置生成对应方言的连接 URL
func dsn() string {
	c := config.Get().Database.Active().Write
	tz := config.Get().App.Timezone

	if dialect() == "mysql" {
		userinfo := ""
		if c.User != "" {
			userinfo = url.UserPassword(c.User, c.Password).String() + "@"
		}
		dsn := fmt.Sprintf("mysql://%stcp(%s:%d)/%s?charset=utf8mb4&parseTime=true&multiStatements=true",
			userinfo, c.Host, c.Port, c.DBName)
		if tz != "" {
			dsn += "&loc=" + url.QueryEscape(tz)
		}
		return dsn
	}

	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   fmt.Sprintf("%s:%d", c.Host, c.Port),
		Path:   c.DBName,
	}
	q := u.Query()
	q.Set("sslmode", c.SSLMode)
	if tz != "" {
		q.Set("TimeZone", tz)
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// printVersion 打印当前迁移版本
func printVersion(m *migrate.Migrate) error {
	v, dirty, err := m.Version()
	if err != nil {
		if err == migrate.ErrNilVersion {
			fmt.Println("当前版本: 0")
			return nil
		}
		return err
	}
	state := "干净（无迁移失败）"
	if dirty {
		state = "存在脏数据（有迁移失败）"
	}
	fmt.Printf("当前版本: %d - %s\n", v, state)
	return nil
}
