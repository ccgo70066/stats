package model

import (
	"time"
)

// PromotionLevel 业务员等级
type PromotionLevel struct {
	ID        uint       `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	Name      string     `gorm:"comment:等级名称;type:varchar(255);not null;default:''" json:"name" binding:"required"`
	Level     int64      `gorm:"comment:等级;type:bigint;not null;default:0;uniqueIndex:uk_promotion_level_level" json:"level"`
	Score     float64    `gorm:"comment:充值流水门槛;type:decimal(20,2);not null;default:0.00;index:idx_promotion_level_status_score,priority:2" json:"score"`
	GiveRate  float64    `gorm:"comment:赠送比例%;type:decimal(10,2);not null;default:0.00" json:"give_rate"`
	Status    bool       `gorm:"comment:状态;type:tinyint(1);not null;default:1;index:idx_promotion_level_status_score,priority:1" json:"status"`
	CreatedAt *time.Time `gorm:"comment:创建时间;type:datetime(3)" json:"created_at"`
}

// TableName 指定 PromotionLevel 模型表名
func (PromotionLevel) TableName() string {
	return "promotion_level"
}
