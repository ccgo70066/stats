// Package biz 存放外部业务库（配置项 database.extra）的数据模型。
// 这些表由既有业务系统维护，不参与本项目的数据库迁移，
// 因此模型显式指定 TableName，也不继承主库的表前缀配置。
package biz

import "time"

// tablePrefix 业务库（mysql_one）的既有表前缀
const tablePrefix = "aa_"

// 用户类型常量（aa_user.type）
const (
	UserTypeUser        = 1 // 普通用户
	UserTypeAnchor      = 2 // 主播
	UserTypeRobot       = 3 // robot
	UserTypeBattleRobot = 4 // battle robot
)

// 用户状态常量（aa_user.status）
const (
	UserStatusBanned = 0 // 封禁
	UserStatusNormal = 1 // 正常
)

// 推广来源常量（aa_user.promotion_from）
const (
	PromotionFromOther     = 0 // 其它
	PromotionFromAnchor    = 1 // 主播侧
	PromotionFromVideo     = 2 // 视频侧
	PromotionFromCommunity = 3 // 社群侧
)

// 用户在线状态常量（aa_user.is_online），由业务系统登录与心跳维护
const (
	UserOffline = 0 // 离线
	UserOnline  = 1 // 在线
)

// User 业务库用户主表
type User struct {
	ID            uint       `gorm:"column:id;primarykey" json:"id"`
	Nickname      string     `gorm:"column:nickname" json:"nickname"`
	Avatar        string     `gorm:"column:avatar" json:"avatar"`
	Type          int        `gorm:"column:type" json:"type"`
	AgentID       int64      `gorm:"column:agent_id" json:"agent_id"` // 所属代理记录 ID，指向主库 promotion_agent.id；0 表示未绑定代理
	IsAgent       int        `gorm:"column:is_agent" json:"is_agent"` // 是否代理：1=代理，0/NULL=非代理，由业务系统维护
	Status        int        `gorm:"column:status" json:"status"`
	Mobile        string     `gorm:"column:mobile" json:"mobile"`
	Email         string     `gorm:"column:email" json:"email"`
	ChannelCode   string     `gorm:"column:channel_code" json:"channel_code"`
	InviteCode    string     `gorm:"column:invite_code" json:"invite_code"`
	ParentID      int64      `gorm:"column:parent_id" json:"parent_id"`             // 上级用户 ID，主播统计下级树展开用；存量数据存在自引用脏值，遍历时须防环
	AnchorTime    *time.Time `gorm:"column:anchor_time" json:"anchor_time"`         // 主播身份获取时间，普通号转主播时记录
	AnchorAdminID int64      `gorm:"column:anchor_admin_id" json:"anchor_admin_id"` // 授予主播身份的后台操作人 admin_id，0=未记录
	PromotionFrom int        `gorm:"column:promotion_from" json:"promotion_from"`   // 推广来源：1=主播侧，2=视频侧，3=社群侧，0=其它，添加代理时写入
	JoinTime      time.Time  `gorm:"column:join_time" json:"join_time"`
	LoginTime     time.Time  `gorm:"column:login_time" json:"login_time"`
}

// TableName 指定 User 模型表名
func (User) TableName() string {
	return tablePrefix + "user"
}
