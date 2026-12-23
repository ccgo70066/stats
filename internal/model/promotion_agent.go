package model

import (
	"time"
)

// PromotionAgent 推广代理
type PromotionAgent struct {
	ID                uint               `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	UserID            int64              `gorm:"comment:绑定用户;type:bigint;not null;default:0" json:"user_id"`
	UserNickname      string             `gorm:"-" json:"user_nickname,omitempty"` // 绑定用户昵称：跨库无关联，列表查询时按 user_id 从业务库 aa_user 批量补出
	CompanyID         int64              `gorm:"comment:公司;type:bigint;not null;default:0;index" json:"company_id"`
	PromotionCompany  *PromotionCompany  `gorm:"foreignKey:CompanyID;references:ID" json:"promotion_company,omitempty"`
	PromoterID        int64              `gorm:"comment:业务部门;type:bigint;not null;default:0;index" json:"promoter_id"`
	PromotionPromoter *PromotionPromoter `gorm:"foreignKey:PromoterID;references:ID" json:"promotion_promoter,omitempty"`
	Code              string             `gorm:"comment:业务员编码;type:varchar(255);not null;default:''" json:"code" binding:"required"`
	// PromotionChannel 所属业务员：代理无 channel 外键，以 Code（即业务员编码）关联 promotion_channel.code，供列表预加载展示所属业务员名称
	PromotionChannel *PromotionChannel `gorm:"foreignKey:Code;references:Code" json:"promotion_channel,omitempty"`
	Balance          float64           `gorm:"comment:余额;type:decimal(10,2);not null;default:0.00" json:"balance"`
	TotalAmount      float64           `gorm:"comment:总收益;type:decimal(10,2);not null;default:0.00" json:"total_amount"`
	Score            *float64          `gorm:"comment:积分;type:decimal(20,2)" json:"score"`
	Level            *int              `gorm:"comment:等级;type:int;default:0" json:"level"`
	TotalRecharge    *float64          `gorm:"comment:累计充值;type:decimal(25,2);default:0.00" json:"total_recharge"`
	TotalCount       *int              `gorm:"comment:累计人数;type:int;default:0" json:"total_count"`
	Remark           string            `gorm:"comment:备注;type:text;not null" json:"remark"`
	Lang             string            `gorm:"comment:界面语言;type:varchar(20);not null;default:''" json:"lang"`
	Status           bool              `gorm:"comment:状态;type:tinyint(1);not null;default:1" json:"status"`
	AddAdminID       uint              `gorm:"comment:添加管理员;type:bigint;not null;default:0" json:"add_admin_id"` // 添加来源：执行「添加代理」的管理员 ID，其他途径创建的为 0
	AddAdmin         *Admin            `gorm:"foreignKey:AddAdminID;references:ID" json:"add_admin,omitempty"`   // 供列表预加载展示添加人名称
	CreatedAt        *time.Time        `gorm:"comment:创建时间;type:datetime(3)" json:"created_at"`
}

// TableName 指定 PromotionAgent 模型表名
func (PromotionAgent) TableName() string {
	return "promotion_agent"
}
