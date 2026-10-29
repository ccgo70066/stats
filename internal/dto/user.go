package dto

import (
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
)

// UserRow 业务用户列表行
// 由业务库 aa_user 联查 aa_user_business 得到余额与累计充值，
// 渠道 / 业务员 / 公司 取自主库推广数据，在服务层按渠道编码批量补全
type UserRow struct {
	ID            uint      `json:"id"`
	Nickname      string    `json:"nickname"`
	Avatar        string    `json:"avatar"`
	Type          int       `json:"type"`
	Status        int       `json:"status"`
	ChannelCode   string    `json:"channel_code"`
	ChannelName   string    `json:"channel_name"`
	PromoterName  string    `json:"promoter_name"`
	CompanyName   string    `json:"company_name"`
	TotalRecharge float64   `json:"total_recharge"`
	Balance       float64   `json:"balance"`
	JoinTime      time.Time `json:"join_time"`
	LoginTime     time.Time `json:"login_time"`

	// AnchorPowers 主播设置列，随列表一并查出，供「设置主播」弹窗回显当前的开关与档位
	biz.AnchorPowers
}

// UserSetAnchorRequest 设置主播请求，可同时调整主播功能权限
type UserSetAnchorRequest struct {
	Powers biz.AnchorPowers `json:"powers"`
}

// UserBalanceRequest 奖励 / 惩罚请求，金额均为正数，方向由操作类型决定
type UserBalanceRequest struct {
	Amount  float64 `json:"amount" binding:"required,gt=0"`
	Comment string  `json:"comment" binding:"required,max=200"`
}

// UserBanRequest 封禁 / 解封请求
type UserBanRequest struct {
	Banned bool `json:"banned"`
}
