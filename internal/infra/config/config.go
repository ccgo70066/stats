package config

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"

	assets "github.com/ai-go-hub/ai-go-admin"
	"github.com/spf13/viper"
)

// 应用配置
type App struct {
	Name     string
	Timezone string
}

// 服务配置
type Server struct {
	Port               int
	TrustedProxies     []string `mapstructure:"trusted_proxies"`
	AdminBaseRoutePath string   `mapstructure:"admin_base_route_path"`
}

// 单个数据库连接配置
type DatabaseSource struct {
	Host            string
	Port            int
	User            string
	Password        string
	DBName          string `mapstructure:"dbname"`
	SSLMode         string `mapstructure:"sslmode"`
	MaxOpenConns    int    `mapstructure:"max_open_conns"`
	MaxIdleConns    int    `mapstructure:"max_idle_conns"`
	ConnMaxLifetime int    `mapstructure:"conn_max_lifetime"`
}

// 读库配置，额外包含 enabled 字段控制是否启用读库
type ReadConfig struct {
	Enabled        bool
	DatabaseSource `mapstructure:",squash"`
}

// 令牌过期时间配置
type TokenExpireConfig struct {
	Admin         int `mapstructure:"admin"`
	AdminRemember int `mapstructure:"admin_remember"`
	Channel       int `mapstructure:"channel"` // 业务员端 token 有效期，单位: 小时
}

// 邮件发送配置（SMTP），用于业务员端邮箱验证码等场景
type MailConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
	From     string `mapstructure:"from"`      // 发件人邮箱，留空时回退 username
	FromName string `mapstructure:"from_name"` // 发件人显示名称，可空
}

// 令牌配置
type TokenConfig struct {
	Driver     string            `mapstructure:"driver"`
	Expire     TokenExpireConfig `mapstructure:"expire"`
	MasterCode string            `mapstructure:"master_code"`
}

// 图标元数据配置
type IconConfig struct {
	EnName string `mapstructure:"en_name"`
	CnName string `mapstructure:"cn_name"`
}

// 验证码开关配置，按接口控制是否启用人机验证
type CaptchaSwitches struct {
	AdminLogin bool `mapstructure:"admin_login"`
}

// 验证码配置
type CaptchaConfig struct {
	Switches        CaptchaSwitches `mapstructure:"switches"`
	Elements        []string        `mapstructure:"elements"`
	Length          int             `mapstructure:"length"`
	ConfusionLength int             `mapstructure:"confusion_length"`
	Expire          int             `mapstructure:"expire"`
	FontPath        string          `mapstructure:"font_path"`
	BackgroundDir   string          `mapstructure:"background_dir"`
	IconDir         string          `mapstructure:"icon_dir"`
	Icons           []IconConfig    `mapstructure:"icons"`
}

// 跨域配置
type CORSConfig struct {
	Origins []string
	Methods []string
	Headers []string
	MaxAge  int `mapstructure:"max_age"`
}

// CDN 配置
type CDNConfig struct {
	URL       string `mapstructure:"url"`
	URLParams string `mapstructure:"url_params"`
}

// 上传配置
// 通过 Type 选择上传驱动（local / minio），切换存储只需修改 type
type UploadConfig struct {
	Type        string      `mapstructure:"type"`
	Dir         string      `mapstructure:"dir"`
	URLPrefix   string      `mapstructure:"url_prefix"`
	MaxSize     int         `mapstructure:"max_size"`
	Filename    string      `mapstructure:"filename"`
	AllowSuffix []string    `mapstructure:"allow_suffix"`
	Minio       MinioConfig `mapstructure:"minio"`
}

// MinioConfig MinIO（S3 兼容）对象存储配置
// 文件访问 URL 复用 cdn.url 前缀，故此处不含独立的访问域名配置
type MinioConfig struct {
	Endpoint  string `mapstructure:"endpoint"`   // 服务地址，形如 127.0.0.1:9000，不含 http(s)://
	AccessKey string `mapstructure:"access_key"` // 访问密钥
	SecretKey string `mapstructure:"secret_key"` // 私密密钥
	Bucket    string `mapstructure:"bucket"`     // 存储桶名称
	UseSSL    bool   `mapstructure:"use_ssl"`    // 是否使用 HTTPS 连接
	Region    string `mapstructure:"region"`     // 区域，建桶时使用，可为空
}

// 单个方言的连接配置（写库 + 读库）
type DatabaseDialect struct {
	Write DatabaseSource `mapstructure:"write"`
	Read  ReadConfig     `mapstructure:"read"`
}

// 额外数据库连接配置
// 键为实例名，供 database.ExtraDB(name) 获取；Type 为空时默认 mysql
type ExtraDatabaseSource struct {
	Type           string `mapstructure:"type"`
	DatabaseSource `mapstructure:",squash"`
}

// TypeOrMySQL 返回条目的数据库类型，未配置时默认 mysql
func (s ExtraDatabaseSource) TypeOrMySQL() string {
	if strings.TrimSpace(s.Type) == "" {
		return "mysql"
	}
	return s.Type
}

// 数据库配置
// 通过 Type 选择使用 mysql 还是 postgres 的连接配置，切换数据库只需修改 type
type DatabaseConfig struct {
	Type     string                         `mapstructure:"type"`
	Prefix   string                         `mapstructure:"prefix"`
	LogLevel string                         `mapstructure:"log_level"` // SQL 日志级别: silent | error | warn | info（info 打印全部 SQL）
	MySQL    DatabaseDialect                `mapstructure:"mysql"`
	Postgres DatabaseDialect                `mapstructure:"postgres"`
	Extra    map[string]ExtraDatabaseSource `mapstructure:"extra"`
}

// Active 返回当前 Type 选中的方言连接配置（mysql / postgres），默认 postgres
func (c DatabaseConfig) Active() DatabaseDialect {
	if strings.ToLower(strings.TrimSpace(c.Type)) == "mysql" {
		return c.MySQL
	}
	return c.Postgres
}

// 队列 Redis 驱动配置
type RedisQueueConfig struct {
	Host         string
	Port         int
	Password     string
	DB           int
	PollInterval int `mapstructure:"poll_interval"` // 延时消息轮询移仓间隔，单位: 秒
}

// 队列 AMQP（RabbitMQ）驱动配置
type AMQPQueueConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	VHost    string `mapstructure:"vhost"`
}

// 队列配置
// 通过 Driver 选择队列后端（redis / amqp），切换驱动只需修改 driver，延时消息两种驱动均支持
type QueueConfig struct {
	Enabled bool             `mapstructure:"enabled"` // 总开关，关闭时不初始化驱动、不启动消费协程
	Driver  string           `mapstructure:"driver"`
	Workers int              `mapstructure:"workers"` // 每个队列启动的消费协程数
	Prefix  string           `mapstructure:"prefix"`  // 队列名称前缀，避免共用实例时冲突
	Redis   RedisQueueConfig `mapstructure:"redis"`
	AMQP    AMQPQueueConfig  `mapstructure:"amqp"`
}

// Google Authenticator 双重认证（TOTP）配置
type TotpConfig struct {
	Enabled bool   `mapstructure:"enabled"` // 总开关，关闭后登录不再要求绑定与动态码校验
	Issuer  string `mapstructure:"issuer"`  // 验证器 App 中展示的标题（扫码后条目标题），为空时回退 app.name
}

// CRUD 代码生成模块配置
type CRUDConfig struct {
	Enabled bool `mapstructure:"enabled"` // 总开关，关闭时后台不注入「CRUD代码生成」菜单且不注册 /admin/crud 路由
}

// 接口节流配置
type ThrottleConfig struct {
	Enabled            bool                `mapstructure:"enabled"`
	Max                float64             `mapstructure:"max"`
	Burst              int                 `mapstructure:"burst"`
	ExpirationTTL      int                 `mapstructure:"expiration_ttl"`
	IgnoreURL          bool                `mapstructure:"ignore_url"`
	Methods            []string            `mapstructure:"methods"`
	Headers            map[string][]string `mapstructure:"headers"`
	StatusCode         int                 `mapstructure:"status_code"`
	Message            string              `mapstructure:"message"`
	MessageContentType string              `mapstructure:"message_content_type"`
}

// 聚合配置
type Config struct {
	App      App
	Server   Server
	Token    TokenConfig
	Mail     MailConfig
	CORS     CORSConfig
	Captcha  CaptchaConfig
	Database DatabaseConfig
	Upload   UploadConfig
	CDN      CDNConfig
	Throttle ThrottleConfig
	Queue    QueueConfig
	Totp     TotpConfig
	CRUD     CRUDConfig
}

var (
	vip    *viper.Viper
	config = new(Config)
	mu     sync.RWMutex
)

// 初始化配置系统
func Init() error {
	if vip == nil {
		vip = viper.New()
		vip.SetConfigType("yaml")

		// 从嵌入资源读取 config 目录下所有 yaml 文件
		names, err := fs.Glob(assets.FS, "config/*.yaml")
		if err != nil {
			return fmt.Errorf("get embedded config files: %w", err)
		}
		for _, name := range names {
			data, err := fs.ReadFile(assets.FS, name)
			if err != nil {
				return fmt.Errorf("read embedded config file %s: %w", name, err)
			}
			if err := vip.MergeConfig(bytes.NewReader(data)); err != nil {
				return fmt.Errorf("merge embedded config file %s: %w", name, err)
			}
		}

		// 加载根目录 .env.yaml 环境配置文件（读取外置文件覆盖，并非嵌入了二进制的文件）
		if f, err := os.Open(".env.yaml"); err == nil {
			defer f.Close()
			if err := vip.MergeConfig(f); err != nil {
				return fmt.Errorf("merge config file .env.yaml: %w", err)
			}
		}

		// 支持环境变量覆盖
		vip.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
		vip.AutomaticEnv()

		// 解析到结构体
		if err := vip.Unmarshal(config); err != nil {
			return fmt.Errorf("unmarshal config: %w", err)
		}
	}
	return nil
}

// 返回全局配置副本
func Get() Config {
	mu.RLock()
	defer mu.RUnlock()
	return *config
}

// 获取 Viper 全局单例
func Viper() *viper.Viper {
	return vip
}

// 是否已经初始化
func Initialized() bool {
	return vip != nil
}
