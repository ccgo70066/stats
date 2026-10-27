package model

import (
	"time"

	"gorm.io/gorm"
)

// PromotionCompany 推广公司
type PromotionCompany struct {
	ID        uint       `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	AdminID   int64      `gorm:"comment:远程下拉;type:bigint;not null;default:0" json:"admin_id"`
	Admin     *Admin     `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	Name      string     `gorm:"comment:公司名称;type:varchar(255);not null;default:''" json:"name" binding:"required"`
	Contact   string     `gorm:"comment:联系人;type:varchar(255);not null;default:''" json:"contact"`
	Mobile    string     `gorm:"comment:电话;type:varchar(255);not null;default:''" json:"mobile"`
	Remark    string     `gorm:"comment:备注;type:text;not null;default:''" json:"remark"`
	Weigh     *int64     `gorm:"comment:权重;type:bigint" json:"weigh"`
	Status    bool       `gorm:"comment:状态;type:tinyint(1);not null;default:true" json:"status"`
	CreatedAt *time.Time `gorm:"comment:创建时间;type:datetime(3)" json:"created_at"`
}

// TableName 指定 PromotionCompany 模型表名
func (PromotionCompany) TableName() string {
	return "promotion_company"
}

// AfterCreate 新增后，若 Weigh 未指定则回填为主键 ID
func (r *PromotionCompany) AfterCreate(tx *gorm.DB) error {
	if r.Weigh != nil && *r.Weigh != 0 {
		return nil
	}
	weigh := int64(r.ID)
	r.Weigh = &weigh
	return tx.Model(r).Update("weigh", r.ID).Error
}
