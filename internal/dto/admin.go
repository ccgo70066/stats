package dto

import (
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/captcha"
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/pkg/copierx"

	"github.com/jinzhu/copier"
)

// Admin 管理员信息
type Admin struct {
	ID          uint   `json:"id"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname"`
	Avatar      string `json:"avatar"`
	Email       string `json:"email"`
	Mobile      string `json:"mobile"`
	LastLoginAt string `json:"last_login_at"`
	LastLoginIP string `json:"last_login_ip"`
	Bio         string `json:"bio"`
	Status      string `json:"status"`
	TotpBound   bool   `json:"totp_bound"`
	CreatedAt   string `json:"created_at"`
}

// AdminSession 管理员会话信息，由认证中间件注入到请求上下文
// 管理员信息任旧是 *model.Admin 并非 dto.Admin
type AdminSession struct {
	*model.Admin
	Token string `json:"token"`
}

// NewAdmin 将 *model.Admin 转换为 *dto.Admin，
// time.Time 类型的字段会被转换为 string，时间格式为 time.DateTime（yyyy-mm-dd h:i:s）
func NewAdmin(m *model.Admin) (*Admin, error) {
	d := &Admin{}
	if err := copier.CopyWithOption(d, m, copier.Option{
		Converters: []copier.TypeConverter{copierx.Time(time.DateTime)},
	}); err != nil {
		return nil, err
	}
	return d, nil
}

// LoginRequest 管理员登录请求参数
type LoginRequest struct {
	Username string          `json:"username" form:"username" binding:"required"`
	Password string          `json:"password" form:"password" binding:"required"`
	Code     string          `json:"code" form:"code"` // Google 验证器 6 位动态码，已绑定二次验证时必填
	Remember bool            `json:"remember" form:"remember"`
	Captcha  captcha.Request `json:"captcha" form:"captcha"`
}

// LoginResponse 管理员登录响应数据，
// 已绑定但未传码时 NeedCode 为 true（前端补填动态码后重新提交）；
// 需首次绑定 Google 验证器时 NeedBind 为 true 且不含 Token，凭 Ticket 调用绑定确认接口换取令牌
// （Admin 为内嵌指针，空序列化时为 null，前端以 need_code / need_bind 字段分流）
type LoginResponse struct {
	*Admin
	Token    string `json:"token,omitempty"`
	NeedCode bool   `json:"need_code"`
	NeedBind bool   `json:"need_bind"`
	Ticket   string `json:"ticket,omitempty"`
	Secret   string `json:"secret,omitempty"` // TOTP 密钥，供无法扫码时手动录入
	QR       string `json:"qr,omitempty"`
}

// LoginConfirmRequest 首次绑定 Google 验证器确认请求参数
type LoginConfirmRequest struct {
	Ticket string `json:"ticket" form:"ticket" binding:"required"`
	Code   string `json:"code" form:"code" binding:"required,len=6,numeric"`
}

// InitResponse 后台初始化响应数据
type InitResponse struct {
	Admin      *Admin            `json:"admin"`
	Super      bool              `json:"super"`
	SiteConfig map[string]string `json:"site_config"`
	Rules      []map[string]any  `json:"rules"`
}

// AdminUpdateRequest 更新管理员请求参数
type AdminUpdateRequest struct {
	Username           string                   `json:"username" binding:"required"`
	Nickname           string                   `json:"nickname" binding:"required"`
	Avatar             string                   `json:"avatar"`
	Email              string                   `json:"email"`
	Mobile             string                   `json:"mobile"`
	Password           string                   `json:"password"`
	Bio                string                   `json:"bio"`
	Status             string                   `json:"status" binding:"required"`
	AdminGroupAccesses []model.AdminGroupAccess `json:"admin_group_accesses"`
}

// AdminCreateRequest 创建管理员请求参数
type AdminCreateRequest struct {
	AdminUpdateRequest
	Password string `json:"password" binding:"required"`
}
