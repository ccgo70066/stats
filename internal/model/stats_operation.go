package model

import (
	"time"
)

// StatsOperation 运营统计
type StatsOperation struct {
	ID               uint              `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	ChannelID        *int64            `gorm:"comment:业务员;type:bigint;default:0;uniqueIndex:idx_stats_operation_channel_id_date,priority:1" json:"channel_id"`
	PromotionChannel *PromotionChannel `gorm:"foreignKey:ChannelID;references:ID" json:"promotion_channel,omitempty"`
	Date             *time.Time        `gorm:"comment:日期;type:date;index:idx_stats_operation_date;uniqueIndex:idx_stats_operation_channel_id_date,priority:2" json:"date"`
	Count            *int              `gorm:"comment:新增人数;type:int;default:0" json:"count"`
	Paid             *int              `gorm:"comment:新增付费;type:int;default:0" json:"paid"`
	Share            *int              `gorm:"comment:新增裂变;type:int;default:0" json:"share"`
	Active           *int              `gorm:"comment:活跃人数;type:int;default:0" json:"active"`
	Amount           *float64          `gorm:"comment:充值金额;type:decimal(22,2);default:0.00" json:"amount"`
}

// TableName 指定 StatsOperation 模型表名
func (StatsOperation) TableName() string {
	return "stats_operation"
}
