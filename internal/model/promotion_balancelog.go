package model

import (
	"time"
)

// PromotionBalancelog 收益变动
type PromotionBalancelog struct {
	ID               uint              `gorm:"type:bigint;primarykey;autoIncrement" json:"id"`
	ChannelID        int64             `gorm:"comment:业务员;type:bigint;not null;default:0;index:idx_promotion_balancelog_channel_id_created_at,priority:1" json:"channel_id"`
	PromotionChannel *PromotionChannel `gorm:"foreignKey:ChannelID;references:ID" json:"promotion_channel,omitempty"`
	Amount           float64           `gorm:"comment:变更数;type:decimal(20,2);not null;default:0.00" json:"amount"`
	Before           float64           `gorm:"comment:变更前;type:decimal(20,2);not null;default:0.00" json:"before"`
	After            float64           `gorm:"comment:变更后;type:decimal(20,2);not null;default:0.00" json:"after"`
	Memo             *string           `gorm:"comment:备注;type:varchar(255);default:''" json:"memo"`
	AdminID          *int64            `gorm:"comment:操作人;type:bigint;default:0;index" json:"admin_id"`
	Admin            *Admin            `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	CreatedAt        time.Time         `gorm:"comment:创建时间;type:datetime;autoCreateTime;index:idx_promotion_balancelog_channel_id_created_at,priority:2" json:"created_at"`
}

// TableName 指定 PromotionBalancelog 模型表名
func (PromotionBalancelog) TableName() string {
	return "promotion_balancelog"
}
