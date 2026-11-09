package model

import (
	"time"

	"gorm.io/gorm"
)

// PromotionPromoter 业务部门
type PromotionPromoter struct {
	ID                uint               `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	PID               int64              `gorm:"comment:上传;type:bigint;not null;default:0;index" json:"p_id"`
	PromotionPromoter *PromotionPromoter `gorm:"foreignKey:PID;references:ID" json:"promotion_promoter,omitempty"`
	CompanyID         int64              `gorm:"comment:公司;type:bigint;not null;default:0;index" json:"company_id"`
	PromotionCompany  *PromotionCompany  `gorm:"foreignKey:CompanyID;references:ID" json:"promotion_company,omitempty"`
	AdminID           int64              `gorm:"comment:登录账号;type:bigint;not null;default:0;index" json:"admin_id"`
	Admin             *Admin             `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	// AdminUsername / AdminPassword 仅用于新增记录时接收登录账号名与明文密码以自动创建 admin 账号，
	// 非数据库字段不参与入库，且 omitempty 保证它们不随查询结果回流至编辑表单
	AdminUsername string     `gorm:"-" json:"admin_username,omitempty"`
	AdminPassword string     `gorm:"-" json:"admin_password,omitempty"`
	Name          string     `gorm:"comment:名称;type:varchar(255);not null;default:''" json:"name" binding:"required"`
	Weigh         *int64     `gorm:"comment:权重;type:bigint" json:"weigh"`
	Remark        string     `gorm:"comment:备注;type:text;not null;default:''" json:"remark"`
	Status        bool       `gorm:"comment:状态;type:tinyint(1);not null;default:true" json:"status"`
	CreatedAt     *time.Time `gorm:"comment:创建时间;type:datetime(3)" json:"created_at"`
	// Children 仅用于列表按 PID 关系组装的树状嵌套，非数据库字段不入库
	Children []*PromotionPromoter `gorm:"-" json:"children,omitempty"`
}

// TableName 指定 PromotionPromoter 模型表名
func (PromotionPromoter) TableName() string {
	return "promotion_promoter"
}

// BuildPromoterTree 将扁平业务部门数据按 PID 关系组装为 children 嵌套的树状结构，返回根节点列表
// pid 为 0、父节点不存在或自引用的节点均视为根节点
func BuildPromoterTree(list []PromotionPromoter) []*PromotionPromoter {
	nodeMap := make(map[uint]*PromotionPromoter, len(list))
	for i := range list {
		nodeMap[list[i].ID] = &list[i]
	}

	roots := make([]*PromotionPromoter, 0, len(list))
	for i := range list {
		node := &list[i]
		parent, ok := nodeMap[uint(node.PID)]
		if node.PID == 0 || !ok || uint(node.PID) == node.ID {
			roots = append(roots, node)
			continue
		}
		parent.Children = append(parent.Children, node)
	}
	return roots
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
