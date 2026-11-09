package model

import "time"

// PromotionAgentPayment 代理收款账号
// 以 (agent_id, type) 唯一约束，保证同一代理的银行卡、钱包各只有一条信息；
// 银行卡使用 payee_name / account / bank_name，钱包使用 currency / address，口径与业务员收款账号一致
type PromotionAgentPayment struct {
	ID             uint            `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	AgentID        int64           `gorm:"comment:代理;type:bigint;not null;default:0;uniqueIndex:uk_agent_type" json:"agent_id"`
	PromotionAgent *PromotionAgent `gorm:"foreignKey:AgentID;references:ID" json:"promotion_agent,omitempty"`
	Type           string          `gorm:"comment:收款方式;type:varchar(16);not null;default:'';uniqueIndex:uk_agent_type" json:"type"`
	PayeeName      string          `gorm:"comment:收款人姓名;type:varchar(255);not null;default:''" json:"payee_name"`
	Account        string          `gorm:"comment:收款账号;type:varchar(255);not null;default:''" json:"account"`
	BankName       string          `gorm:"comment:收款银行名称;type:varchar(255);not null;default:''" json:"bank_name"`
	Currency       string          `gorm:"comment:币种;type:varchar(32);not null;default:''" json:"currency"`
	Address        string          `gorm:"comment:交易地址;type:varchar(255);not null;default:''" json:"address"`
	CreatedAt      *time.Time      `gorm:"comment:创建时间;type:datetime(3)" json:"created_at"`
	UpdatedAt      *time.Time      `gorm:"comment:更新时间;type:datetime(3)" json:"updated_at"`
}

// TableName 指定 PromotionAgentPayment 模型表名
func (PromotionAgentPayment) TableName() string {
	return "promotion_agent_payment"
}
