package dto

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
)

// ChannelSession 渠道端会话信息，由渠道认证中间件注入到请求上下文
// 渠道信息沿用 *model.PromotionChannel 并非 DTO，与 AdminSession 口径一致
type ChannelSession struct {
	*model.PromotionChannel
	Token string `json:"token"`
}

// ChannelSendCodeRequest 渠道端登录验证码发送请求
type ChannelSendCodeRequest struct {
	Username string `json:"username" binding:"required,email" example:"test@example.com"` // 登录邮箱（promotion_channel.username）
}

// ChannelLoginRequest 渠道端登录请求，Code 为邮箱收到的 6 位数字验证码
type ChannelLoginRequest struct {
	Username string `json:"username" binding:"required,email" example:"test@example.com"`
	Code     string `json:"code" binding:"required,len=6,number" example:"123123"`
}

// ChannelLoginResponse 渠道端登录响应，前端持 Token 以后请求走 Authorization: Bearer
type ChannelLoginResponse struct {
	Token     string `json:"token"`
	ExpiredAt string `json:"expired_at"`
}

// ChannelProfile 渠道资料（渠道中心首页），指针字段已归一为零值，便于前端直接消费
type ChannelProfile struct {
	ID            uint    `json:"id"`
	Name          string  `json:"name"`
	Code          string  `json:"code"`
	Username      string  `json:"username"`
	LinkURL       string  `json:"link_url"`
	CompanyName   string  `json:"company_name"`
	PromoterName  string  `json:"promoter_name"`
	Level         int     `json:"level"`
	Balance       float64 `json:"balance"`
	Score         float64 `json:"score"`
	TotalAmount   float64 `json:"total_amount"`
	TotalRecharge float64 `json:"total_recharge"`
	TotalCount    int     `json:"total_count"`
	Status        bool    `json:"status"`
	CreatedAt     string  `json:"created_at"`
}

// ApiPageRequest 渠道端通用分页请求，排序与条件检索不对外放开
type ApiPageRequest struct {
	Page  int `json:"page" example:"1"`
	Limit int `json:"limit" example:"10"`
}
