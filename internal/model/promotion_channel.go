package model

import (
	"time"

	"gorm.io/gorm"
)

// PromotionChannel 推广渠道
type PromotionChannel struct {
	ID                uint               `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	CompanyID         int64              `gorm:"comment:公司;type:bigint;not null;default:0;index" json:"company_id" binding:"required"`
	PromotionCompany  *PromotionCompany  `gorm:"foreignKey:CompanyID;references:ID" json:"promotion_company,omitempty"`
	PromoterID        int64              `gorm:"comment:业务员;type:bigint;not null;default:0;index" json:"promoter_id" binding:"required"`
	PromotionPromoter *PromotionPromoter `gorm:"foreignKey:PromoterID;references:ID" json:"promotion_promoter,omitempty"`
	AdminID           int64              `gorm:"comment:登录账号;type:bigint;not null;default:0;index" json:"admin_id"`
	Admin             *Admin             `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	// AdminUsername / AdminPassword 仅用于新增记录时接收后台登录账号名与明文密码以自动创建 admin 账号，
	// 非数据库字段不参与入库，且 omitempty 保证它们不随查询结果回流至编辑表单
	AdminUsername string     `gorm:"-" json:"admin_username,omitempty"`
	AdminPassword string     `gorm:"-" json:"admin_password,omitempty"`
	Name          string     `gorm:"comment:渠道名称;type:varchar(255);not null;default:''" json:"name" binding:"required"`
	Code          *string    `gorm:"comment:渠道编码;type:varchar(255);default:'';uniqueIndex:uk_promotion_channel_code" json:"code"`                                     // 渠道编码：新增时留空由服务端自动生成（6 位大写字母 + 数字）并提交时判重，生成后不允许修改
	Username      string     `gorm:"comment:登录邮箱;type:varchar(255);not null;default:'';uniqueIndex:uk_promotion_channel_username" json:"username" binding:"required"` // Username 渠道登录邮箱：全表唯一（服务层判重 + 索引兜底并发），新增/编辑时兼校验邮箱格式
	Score         *float64   `gorm:"comment:积分;type:decimal(20,2)" json:"score"`
	Level         *int       `gorm:"comment:等级;type:int;default:0;index" json:"level"`
	Balance       float64    `gorm:"comment:余额;type:decimal(10,2);not null;default:0" json:"balance"`
	TotalAmount   float64    `gorm:"comment:总收益;type:decimal(10,2);not null;default:0" json:"total_amount"`
	TotalRecharge *float64   `gorm:"comment:累计充值;type:decimal(25,2);default:0.00" json:"total_recharge"`
	TotalCount    *int       `gorm:"comment:累计人数;type:int;default:0" json:"total_count"`
	UserID        int64      `gorm:"comment:绑定用户;type:bigint;not null;default:0" json:"user_id"`
	Weigh         *int64     `gorm:"comment:权重;type:bigint" json:"weigh"`
	Remark        string     `gorm:"comment:备注;type:text;not null" json:"remark"`
	Status        bool       `gorm:"comment:状态;type:tinyint(1);not null;default:1" json:"status"`
	CreatedAt     *time.Time `gorm:"comment:创建时间;type:datetime(3)" json:"created_at"`
	// LinkURL 渠道推广链接：由配置项 prefix_url 与渠道编码拼接而成，
	// 非数据库字段不入库，仅随列表输出供后台展示与复制
	LinkURL string `gorm:"-" json:"link_url,omitempty"`
}

// TableName 指定 PromotionChannel 模型表名
func (PromotionChannel) TableName() string {
	return "promotion_channel"
}

// AfterCreate 新增后，若 Weigh 未指定则回填为主键 ID
func (r *PromotionChannel) AfterCreate(tx *gorm.DB) error {
	if r.Weigh != nil && *r.Weigh != 0 {
		return nil
	}
	weigh := int64(r.ID)
	r.Weigh = &weigh
	return tx.Model(r).Update("weigh", r.ID).Error
}
