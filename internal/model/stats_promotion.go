package model

import (
	"time"
)

// StatsPromotion 推广统计
type StatsPromotion struct {
	ID                uint              `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	ChannelID         *int64            `gorm:"comment:业务员;type:bigint;default:0;uniqueIndex:idx_stats_promotion_channel_id_date,priority:1" json:"channel_id"`
	PromotionChannel  *PromotionChannel `gorm:"foreignKey:ChannelID;references:ID" json:"promotion_channel,omitempty"`
	Date              *time.Time        `gorm:"comment:日期;type:date;index:idx_stats_promotion_date;uniqueIndex:idx_stats_promotion_channel_id_date,priority:2" json:"date"`
	ShareRate         *float64          `gorm:"comment:分成比例%;type:decimal(10,2);default:0.00" json:"share_rate"`
	TotalAmount       *float64          `gorm:"comment:总分成;type:decimal(22,2);default:0.00" json:"total_amount"`
	Amount            *float64          `gorm:"comment:剩余分成;type:decimal(22,2);default:0.00" json:"amount"`
	TodayRecharge     *float64          `gorm:"comment:今日团队充值;type:decimal(22,2);default:0.00" json:"today_recharge"`
	YesterdayRecharge *float64          `gorm:"comment:昨日团队充值;type:decimal(22,2);default:0.00" json:"yesterday_recharge"`
	Count             *int64            `gorm:"comment:人数;type:bigint;default:0" json:"count"`
	TodayCount        *int              `gorm:"comment:今日新增;type:int;default:0" json:"today_count"`
	YesterdayCount    *int              `gorm:"comment:昨日新增;type:int;default:0" json:"yesterday_count"`
	MonthCount        *int              `gorm:"comment:本月新增;type:int;default:0" json:"month_count"`
	LastMonthCount    *int              `gorm:"comment:上月新增;type:int;default:0" json:"last_month_count"`
}

// TableName 指定 StatsPromotion 模型表名
func (StatsPromotion) TableName() string {
	return "stats_promotion"
}
