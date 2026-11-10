package model

import (
	"time"
)

// PromotionScoreLog 积分变动
type PromotionScoreLog struct {
	ID               uint              `gorm:"type:bigint;primarykey;autoIncrement" json:"id"`
	ChannelID        int64             `gorm:"comment:业务员;type:bigint;not null;default:0;index:idx_promotion_score_log_channel_id_created_at,priority:1" json:"channel_id"`
	PromotionChannel *PromotionChannel `gorm:"foreignKey:ChannelID;references:ID" json:"promotion_channel,omitempty"`
	Score            float64           `gorm:"comment:变更积分;type:decimal(20,2);not null;default:0.00" json:"score"`
	Before           float64           `gorm:"comment:变更前积分;type:decimal(20,2);not null;default:0.00" json:"before"`
	After            float64           `gorm:"comment:变更后积分;type:decimal(20,2);not null;default:0.00" json:"after"`
	Memo             *string           `gorm:"comment:备注;type:varchar(255);default:''" json:"memo"`
	AdminID          *int64            `gorm:"comment:操作人;type:bigint;default:0;index" json:"admin_id"`
	Admin            *Admin            `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	CreatedAt        time.Time         `gorm:"comment:创建时间;type:datetime;autoCreateTime;index:idx_promotion_score_log_channel_id_created_at,priority:2" json:"created_at"`
}

// TableName 指定 PromotionScoreLog 模型表名
func (PromotionScoreLog) TableName() string {
	return "promotion_score_log"
}
