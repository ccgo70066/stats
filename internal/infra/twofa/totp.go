package twofa

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// qrSize 二维码图片边长（像素）
const qrSize = 240

// Binding 首次绑定 Google 验证器时下发的物料
type Binding struct {
	Secret string // TOTP 密钥（Base32），供无法扫码时手动录入，随票据内存持有并下发
	QR     string // QR 图片 PNG data URL
}

// NewBinding 为指定账号生成 TOTP 密钥及扫码绑定物料
func NewBinding(username string) (*Binding, error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      issuerName(),
		AccountName: username,
	})
	if err != nil {
		return nil, err
	}

	img, err := key.Image(qrSize, qrSize)
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}

	return &Binding{
		Secret: key.Secret(),
		QR:     "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()),
	}, nil
}

// Verify 校验 6 位动态验证码；参数为 Google Authenticator 兼容配置
// （SHA1 / 6 位 / 30s 周期），Skew 取 2 个窗口（容忍 ±60s 时钟偏差，
// 默认 Skew=1 仅 ±30s，手机走时稍不准即会校验失败）
func Verify(secret, code string) bool {
	ok, _ := totp.ValidateCustom(strings.TrimSpace(code), strings.TrimSpace(secret), time.Now(), totp.ValidateOpts{
		Period:    30,
		Skew:      2,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	return ok
}

// issuerName 扫码应用中展示的标题（issuer），优先取 totp.issuer 配置，
// 为空时回退应用名称，仍未配置时使用默认值
func issuerName() string {
	if issuer := strings.TrimSpace(config.Get().Totp.Issuer); issuer != "" {
		return issuer
	}
	if name := strings.TrimSpace(config.Get().App.Name); name != "" {
		return name
	}
	return "AI GO ADMIN"
}
