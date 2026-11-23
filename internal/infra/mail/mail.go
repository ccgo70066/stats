// Package mail 提供基于 SMTP 的邮件发送能力（配置项 mail）
// 当前主要服务于业务员端邮箱验证码的下发
package mail

import (
	"errors"
	"fmt"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/config"

	"gopkg.in/gomail.v2"
)

// Send 发送一封邮件，body 为 HTML 正文
// 未配置 mail.host 时直接报错，避免静默丢信
func Send(to, subject, body string) error {
	cfg := config.Get().Mail
	if cfg.Host == "" || cfg.Username == "" {
		return errors.New("mail service is not configured, cannot send verification code")
	}

	from := cfg.From
	if from == "" {
		from = cfg.Username
	}
	fromAddr := from
	if cfg.FromName != "" {
		fromAddr = fmt.Sprintf("%s <%s>", cfg.FromName, from)
	}

	msg := gomail.NewMessage()
	msg.SetHeader("From", fromAddr)
	msg.SetHeader("To", to)
	msg.SetHeader("Subject", subject)
	msg.SetBody("text/html", body)

	// gomail 在 465 端口默认走 SSL，其余端口优先 STARTTLS（NewDialer 内置该判定）
	dialer := gomail.NewDialer(cfg.Host, cfg.Port, cfg.Username, cfg.Password)
	if err := dialer.DialAndSend(msg); err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}
	return nil
}
