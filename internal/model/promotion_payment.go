package model

import "time"

// 收款方式枚举：银行卡、钱包（USDT 等虚拟币），每种方式在同一业务员下仅维护一条记录
const (
	PaymentTypeBank   = "bank"   // 银行卡
	PaymentTypeWallet = "wallet" // 钱包
)

// PromotionChannelPayment 业务员收款账号
// 以 (channel_id, type) 唯一约束，保证同一业务员的银行卡、钱包各只有一条信息；
// 银行卡使用 payee_name / account / bank_name，钱包使用 currency / address
type PromotionChannelPayment struct {
	ID               uint              `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	ChannelID        int64             `gorm:"comment:业务员;type:bigint;not null;default:0;uniqueIndex:uk_channel_type" json:"channel_id"`
	PromotionChannel *PromotionChannel `gorm:"foreignKey:ChannelID;references:ID" json:"promotion_channel,omitempty"`
	Type             string            `gorm:"comment:收款方式;type:varchar(16);not null;default:'';uniqueIndex:uk_channel_type" json:"type"`
	PayeeName        string            `gorm:"comment:收款人姓名;type:varchar(255);not null;default:''" json:"payee_name"`
	Account          string            `gorm:"comment:收款账号;type:varchar(255);not null;default:''" json:"account"`
	BankName         string            `gorm:"comment:收款银行名称;type:varchar(255);not null;default:''" json:"bank_name"`
	Currency         string            `gorm:"comment:币种;type:varchar(32);not null;default:''" json:"currency"`
	Address          string            `gorm:"comment:交易地址;type:varchar(255);not null;default:''" json:"address"`
	CreatedAt        *time.Time        `gorm:"comment:创建时间;type:datetime(3)" json:"created_at"`
	UpdatedAt        *time.Time        `gorm:"comment:更新时间;type:datetime(3)" json:"updated_at"`
}

// TableName 指定 PromotionChannelPayment 模型表名
func (PromotionChannelPayment) TableName() string {
	return "promotion_channel_payment"
}
