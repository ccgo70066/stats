package biz

import "time"

// 支付订单状态（aa_payx_order.status）
const (
	PayOrderStatusFailed      = 0 // 支付失败
	PayOrderStatusSuccess     = 1 // 支付成功
	PayOrderStatusSysCreated  = 3 // 系统下单
	PayOrderStatusChanCreated = 4 // 渠道下单
	PayOrderStatusRefunded    = 5 // 已退款
)

// 补单标记（aa_payx_order.is_reorder）
const (
	PayOrderReorderBackendRecharge = 2 // 后台充值（奖惩中「后台充值」操作生成的补单订单）
)

// PayxOrder 业务库支付订单表
// 对账口径下只关心 status=1（支付成功）的记录，其余状态由业务系统自行流转
type PayxOrder struct {
	ID           uint       `gorm:"column:id;primarykey;autoIncrement" json:"id"`
	OrderNo      string     `gorm:"column:order_no" json:"order_no"`
	TradeNo      string     `gorm:"column:trade_no" json:"trade_no"`
	UserID       uint       `gorm:"column:user_id" json:"user_id"`
	MethodID     uint       `gorm:"column:method_id" json:"method_id"` // 支付渠道（aa_payx_method）
	NetworkID    string     `gorm:"column:network_id" json:"network_id"`
	Amount       float64    `gorm:"column:amount" json:"amount"`
	PayAmount    float64    `gorm:"column:pay_amount" json:"pay_amount"`
	ExtraAmount  float64    `gorm:"column:extra_amount" json:"extra_amount"`
	CurrencyCode string     `gorm:"column:currency_code" json:"currency_code"`
	CurrencyRate float64    `gorm:"column:currency_rate" json:"currency_rate"`
	Status       int        `gorm:"column:status" json:"status"`
	IsReorder    int        `gorm:"column:is_reorder" json:"is_reorder"`
	Promocode    string     `gorm:"column:promocode" json:"promocode"`
	PayAddress   string     `gorm:"column:pay_address" json:"pay_address"`
	CreatedAt    time.Time  `gorm:"column:created_at" json:"created_at"`
	PaidAt       *time.Time `gorm:"column:paid_at" json:"paid_at"`
	ReorderAdmin *int64     `gorm:"column:reorder_admin" json:"reorder_admin"`
	ReorderAt    *time.Time `gorm:"column:reorder_at" json:"reorder_at"`
}

// TableName 指定 PayxOrder 模型表名
func (PayxOrder) TableName() string {
	return tablePrefix + "payx_order"
}
