package biz

// GoodsRecoveryPendingStatuses 取回记录中视为「取回中」的状态集合（aa_goods_recovery.status）：
// 这些状态下记录的 purchase_price 求和计入用户列表的「取回金额」
var GoodsRecoveryPendingStatuses = []int{1, 2}

// GoodsRecovery 业务库取回记录表
// 用户列表按 user_id 聚合 status ∈ GoodsRecoveryPendingStatuses 的 purchase_price 得到「取回中」金额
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
