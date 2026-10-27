package model

import (
	"time"

	"gorm.io/gorm"
)

// PromotionPromoter 推广员
type PromotionPromoter struct {
	ID               uint              `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	CompanyID        int64             `gorm:"comment:公司;type:bigint;not null;default:0" json:"company_id"`
	PromotionCompany *PromotionCompany `gorm:"foreignKey:CompanyID;references:ID" json:"promotion_company,omitempty"`
	AdminID          int64             `gorm:"comment:登录账号;type:bigint;not null;default:0" json:"admin_id"`
	Admin            *Admin            `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	Code             string            `gorm:"comment:渠道码;type:varchar(255);not null;default:''" json:"code"`
	Weigh            *int64            `gorm:"comment:权重;type:bigint" json:"weigh"`
	Remark           string            `gorm:"comment:备注;type:text;not null;default:''" json:"remark"`
	Status           bool              `gorm:"comment:状态;type:tinyint(1);not null;default:true" json:"status"`
	CreatedAt        *time.Time        `gorm:"comment:创建时间;type:datetime(3)" json:"created_at"`
}

// TableName 指定 PromotionPromoter 模型表名
func (PromotionPromoter) TableName() string {
	return "promotion_promoter"
}

// AfterCreate 新增后，若 Weigh 未指定则回填为主键 ID
func (r *PromotionPromoter) AfterCreate(tx *gorm.DB) error {
	if r.Weigh != nil && *r.Weigh != 0 {
		return nil
	}
	weigh := int64(r.ID)
	r.Weigh = &weigh
	return tx.Model(r).Update("weigh", r.ID).Error
}
