package auth

import (
	"errors"

	"github.com/ai-go-hub/ai-go-admin/internal/dto"
	"github.com/ai-go-hub/ai-go-admin/internal/service"
)

// AuthExtension 管理员操作扩展参数
type AuthExtension struct {
	AdminSession *dto.AdminSession
	Lang         string // 当前请求语言标识（如 en、zh-cn），用于按语言输出多语言内容
}

// sessionFrom 从扩展参数中取出管理员会话信息
func sessionFrom(opts service.Options) (*dto.AdminSession, error) {
	ext, ok := opts.Extension.(*AuthExtension)
	if !ok || ext.AdminSession == nil {
		return nil, errors.New("invalid parameters: AdminSession data missing")
	}
	return ext.AdminSession, nil
}
