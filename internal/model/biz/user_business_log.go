package biz

import "time"

// 资金明细变动类型（aa_user_business_log_v2.cate）
const (
	LogCateDecrease = 0 // 减少
	LogCateIncrease = 1 // 增加
)

// 资金明细变动来源（aa_user_business_log_v2.from）
// 10=充值,11=邀请,12=分解,14=官方奖励,18=促销码赠送,20=开箱,22=参与对战,23=ROLL房,31=对战退回
const (
	LogFromRecharge           = 10 // 充值
	LogFromOfficialBonus      = 14 // 官方奖励（后台奖惩均归此来源，靠 cate 区分增减）
	LogFromOfficialPunishment = 25 // 官方奖励（后台奖惩均归此来源，靠 cate 区分增减）
)

// UserBusinessLog 业务库用户资金明细
type UserBusinessLog struct {
	ID           uint      `gorm:"column:id;primarykey;autoIncrement" json:"id"`
	UserID       uint      `gorm:"column:user_id" json:"user_id"`
	Cate         int       `gorm:"column:cate" json:"cate"`
	From         int       `gorm:"column:from" json:"from"`
	OriginAmount float64   `gorm:"column:origin_amount" json:"origin_amount"` // 变更前余额
	ChangeAmount float64   `gorm:"column:change_amount" json:"change_amount"` // 变更数额
	Amount       float64   `gorm:"column:amount" json:"amount"`               // 变更后余额
	Comment      string    `gorm:"column:comment" json:"comment"`
	AdminID      uint      `gorm:"column:admin_id" json:"admin_id"`
	CreateTime   time.Time `gorm:"column:create_time;autoCreateTime" json:"create_time"`
}

// TableName 指定 UserBusinessLog 模型表名
func (UserBusinessLog) TableName() string {
	return tablePrefix + "user_business_log_v2"
}
