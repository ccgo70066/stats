package biz

// CountryAll 业务库国家全量表：按 aa_user.country_id 关联
type CountryAll struct {
	ID     int    `gorm:"column:id;primarykey" json:"id"`
	Name   string `gorm:"column:name" json:"name"`
	NameEn string `gorm:"column:name_en" json:"name_en"`
	NameZh string `gorm:"column:name_zh" json:"name_zh"`
	Code   string `gorm:"column:code" json:"code"`
}

// TableName 指定 CountryAll 模型表名
func (CountryAll) TableName() string {
	return tablePrefix + "country_all"
}
