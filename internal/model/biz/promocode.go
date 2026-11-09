package biz

import "time"

// 促销码类型（aa_payx_promocode.type）
const (
	PromocodeTypeRatio = 1 // 比例（按百分比赠送，受 promocode_max_limit 封顶）
	PromocodeTypeFixed = 2 // 固定（固定金额，不受比例上限约束）
)

// 促销码状态（aa_payx_promocode.status）
const (
	PromocodeStatusDisabled = 0 // 禁用
	PromocodeStatusEnabled  = 1 // 启用
)

// PromocodeMaxLimitConfigName 促销码比例上限在 aa_config 表中的配置名
const PromocodeMaxLimitConfigName = "promocode_max_limit"

// PayxPromocode 业务库促销码表
// 由业务系统维护，本项目后台提供增删改查；所属用户的数据权限以用户业务员编码为准
type PayxPromocode struct {
	ID          uint      `gorm:"column:id;primarykey" json:"id"`
	UserID      int       `gorm:"column:user_id" json:"user_id"`
	Code        string    `gorm:"column:code" json:"code"`
	Type        int       `gorm:"column:type" json:"type"`
	Value       float64   `gorm:"column:value" json:"value"`
	UseCount    int       `gorm:"column:use_count" json:"use_count"`
	TotalAmount float64   `gorm:"column:total_amount" json:"total_amount"`
	Status      int       `gorm:"column:status" json:"status"`
	CreateTime  time.Time `gorm:"column:create_time" json:"create_time"`
}

// TableName 指定 PayxPromocode 模型表名
func (PayxPromocode) TableName() string {
	return tablePrefix + "payx_promocode"
}

// ConfigItem 业务库配置表 aa_config 的单条记录，仅读取 name/value 用于取促销码比例上限
type ConfigItem struct {
	ID    uint   `gorm:"column:id;primarykey" json:"id"`
	Name  string `gorm:"column:name" json:"name"`
	Value string `gorm:"column:value" json:"value"`
}

// TableName 指定 ConfigItem 模型表名
func (ConfigItem) TableName() string {
	return tablePrefix + "config"
}
