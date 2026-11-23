package biz

// UserThird 业务库第三方绑定表：openid 标识第三方账号，user_id 为其绑定的平台用户 ID
type UserThird struct {
	ID     uint   `gorm:"column:id;primarykey" json:"id"`
	UserID int64  `gorm:"column:user_id" json:"user_id"`
	OpenID string `gorm:"column:openid" json:"openid"`
}

// TableName 指定 UserThird 模型表名
func (UserThird) TableName() string {
	return tablePrefix + "user_third"
}
