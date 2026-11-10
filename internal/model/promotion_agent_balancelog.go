package model

import (
	"time"
)

// PromotionAgentBalancelog 代理收益变动
type PromotionAgentBalancelog struct {
	ID             uint            `gorm:"type:bigint;primarykey;autoIncrement" json:"id"`
	AgentID        int64           `gorm:"comment:代理;type:bigint;not null;default:0;index:idx_promotion_agent_balancelog_agent_id_created_at,priority:1" json:"agent_id"`
	PromotionAgent *PromotionAgent `gorm:"foreignKey:AgentID;references:ID" json:"promotion_agent,omitempty"`
	Amount         float64         `gorm:"comment:变更数;type:decimal(20,2);not null;default:0.00" json:"amount"`
	Before         float64         `gorm:"comment:变更前;type:decimal(20,2);not null;default:0.00" json:"before"`
	After          float64         `gorm:"comment:变更后;type:decimal(20,2);not null;default:0.00" json:"after"`
	Memo           *string         `gorm:"comment:备注;type:varchar(255);default:''" json:"memo"`
	AdminID        *int64          `gorm:"comment:操作人;type:bigint;default:0;index" json:"admin_id"`
	Admin          *Admin          `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	CreatedAt      time.Time       `gorm:"comment:创建时间;type:datetime;autoCreateTime;index:idx_promotion_agent_balancelog_agent_id_created_at,priority:2" json:"created_at"`
}

// TableName 指定 PromotionAgentBalancelog 模型表名
func (PromotionAgentBalancelog) TableName() string {
	return "promotion_agent_balancelog"
}
