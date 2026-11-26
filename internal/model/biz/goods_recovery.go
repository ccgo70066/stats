package biz

// GoodsRecoveryAmountStatuses 计入用户列表「取回金额」的取回订单状态集合（aa_goods_recovery.status）
var GoodsRecoveryAmountStatuses = []int{3, 12}

// GoodsRecovery 业务库取回记录表
// 用户列表按 user_id 聚合 status ∈ GoodsRecoveryAmountStatuses 的 purchase_price 得到「取回金额」
type GoodsRecovery struct {
	ID            uint    `gorm:"column:id;primarykey;autoIncrement" json:"id"`
	UserID        int     `gorm:"column:user_id" json:"user_id"`
	PurchasePrice float64 `gorm:"column:purchase_price" json:"purchase_price"` // 取回采购价
	Status        int     `gorm:"column:status" json:"status"`
}

// TableName 指定 GoodsRecovery 模型表名
func (GoodsRecovery) TableName() string {
	return tablePrefix + "goods_recovery"
}
