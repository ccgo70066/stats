package dto

import "time"

// PromotionInfo 主库推广数据补全出的业务员 / 业务部门 / 公司信息
// 由用户服务按业务员编码批量回填，业务库 SQL 无法直接下推，供用户列表与充值记录共用
type PromotionInfo struct {
	ChannelName  string `json:"channel_name"`
	PromoterName string `json:"promoter_name"`
	CompanyName  string `json:"company_name"`
}

// UserRechargeRow 用户充值记录行
// 取业务库 aa_payx_order 与 aa_user 联查（下单用户与上级用户），
// 业务员 / 业务部门 / 公司 取自主库推广数据，在服务层按业务员编码批量补全
type UserRechargeRow struct {
	ID           uint       `json:"id"`
	OrderNo      string     `json:"order_no"`
	TradeNo      string     `json:"trade_no"`
	UserID       uint       `json:"user_id"`
	UserType     int        `json:"user_type"` // 下单用户类型（aa_user.type：1=普通用户,2=主播,…）
	Nickname     string     `json:"nickname"`
	ParentUserID uint       `json:"parent_user_id"`
	ParentNick   string     `json:"parent_nick"`
	IsAgent      int        `json:"-"`             // 下单用户 aa_user.is_agent（1=代理），仅供服务端判定代理用户，不外抛
	IsAgentUser  bool       `json:"is_agent_user"` // 代理用户：aa_user.is_agent=1，前端按此将下单用户 ID 显示为橘色
	ChannelCode  string     `json:"channel_code"`
	Amount       float64    `json:"amount"`
	ExtraAmount  float64    `json:"extra_amount"`
	PayAmount    float64    `json:"pay_amount"`
	CurrencyCode string     `json:"currency_code"`
	Status       int        `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	PaidAt       *time.Time `json:"paid_at"`
	IsReorder    int        `json:"is_reorder"`
	ReorderAt    *time.Time `json:"reorder_at"`
	// ReorderAdmin 后台充值订单的操作人主库管理员 ID（aa_payx_order.reorder_admin），仅供服务层跨库回填昵称，不下发
	ReorderAdmin int64 `json:"-"`
	// OperatorNick 后台充值操作人昵称，服务层按 ReorderAdmin 从主库补全；非后台充值记录为空
	OperatorNick string `json:"operator_nick"`

	// PromotionInfo 业务员 / 业务部门 / 公司，服务层跨库补全
	PromotionInfo
}
