package biz

import "time"

// StatUserDaily 业务库用户日统计宽表（aa_stat_user_daily），由主后台统计任务写入，推广后台只读
type StatUserDaily struct {
	ID                  uint       `gorm:"column:id;primarykey" json:"id"`
	UserID              int64      `gorm:"column:user_id" json:"user_id"`
	StatDate            time.Time  `gorm:"column:stat_date" json:"stat_date"`
	UserType            int        `gorm:"column:user_type" json:"user_type"`
	AnchorID            int64      `gorm:"column:anchor_id" json:"anchor_id"`
	ChannelCode         string     `gorm:"column:channel_code" json:"channel_code"`
	IsNew               int        `gorm:"column:is_new" json:"is_new"`
	IsActive            int        `gorm:"column:is_active" json:"is_active"`
	RechargeAmount      float64    `gorm:"column:recharge_amount" json:"recharge_amount"`
	RechargeCoin        float64    `gorm:"column:recharge_coin" json:"recharge_coin"`
	RechargeCard        float64    `gorm:"column:recharge_card" json:"recharge_card"`
	RechargeSkin        float64    `gorm:"column:recharge_skin" json:"recharge_skin"`
	RechargeAdmin       float64    `gorm:"column:recharge_admin" json:"recharge_admin"`
	RechargeBonusPromo  float64    `gorm:"column:recharge_bonus_promo" json:"recharge_bonus_promo"`
	RechargeBonusMethod float64    `gorm:"column:recharge_bonus_method" json:"recharge_bonus_method"`
	WelfareFreeBox      float64    `gorm:"column:welfare_free_box" json:"welfare_free_box"`
	WelfareRoll         float64    `gorm:"column:welfare_roll" json:"welfare_roll"`
	WelfareAdminGrant   float64    `gorm:"column:welfare_admin_grant" json:"welfare_admin_grant"`
	WelfareLevel        float64    `gorm:"column:welfare_level" json:"welfare_level"`
	WelfareOther        float64    `gorm:"column:welfare_other" json:"welfare_other"`
	BoxAmount           float64    `gorm:"column:box_amount" json:"box_amount"`
	BattleAmount        float64    `gorm:"column:battle_amount" json:"battle_amount"`
	ContractAmount      float64    `gorm:"column:contract_amount" json:"contract_amount"`
	UpgradeAmount       float64    `gorm:"column:upgrade_amount" json:"upgrade_amount"`
	BoxOutput           float64    `gorm:"column:box_output" json:"box_output"`
	BattleOutput        float64    `gorm:"column:battle_output" json:"battle_output"`
	ContractOutput      float64    `gorm:"column:contract_output" json:"contract_output"`
	UpgradeOutput       float64    `gorm:"column:upgrade_output" json:"upgrade_output"`
	RollOutput          float64    `gorm:"column:roll_output" json:"roll_output"`
	PickupAmount        float64    `gorm:"column:pickup_amount" json:"pickup_amount"`
	PickupPurchase      float64    `gorm:"column:pickup_purchase" json:"pickup_purchase"`
	ReturnAmount        float64    `gorm:"column:return_amount" json:"return_amount"`
	DecomposeAmount     float64    `gorm:"column:decompose_amount" json:"decompose_amount"`
	SubRechargeAmount   float64    `gorm:"column:sub_recharge_amount" json:"sub_recharge_amount"`
	SubConsumeAmount    float64    `gorm:"column:sub_consume_amount" json:"sub_consume_amount"`
	InviteRewardAmount  float64    `gorm:"column:invite_reward_amount" json:"invite_reward_amount"`
	RechargeCount       int        `gorm:"column:recharge_count" json:"recharge_count"`
	BoxOrders           int        `gorm:"column:box_orders" json:"box_orders"`
	BattleOrders        int        `gorm:"column:battle_orders" json:"battle_orders"`
	ContractOrders      int        `gorm:"column:contract_orders" json:"contract_orders"`
	UpgradeOrders       int        `gorm:"column:upgrade_orders" json:"upgrade_orders"`
	RollOrders          int        `gorm:"column:roll_orders" json:"roll_orders"`
	FreeboxOrders       int        `gorm:"column:freebox_orders" json:"freebox_orders"`
	BalanceEnd          float64    `gorm:"column:balance_end" json:"balance_end"`
	InventoryEnd        float64    `gorm:"column:inventory_end" json:"inventory_end"`
	FinalizedAt         *time.Time `gorm:"column:finalized_at" json:"finalized_at"`
	CreateTime          time.Time  `gorm:"column:create_time" json:"create_time"`
	UpdateTime          time.Time  `gorm:"column:update_time" json:"update_time"`
}

// TableName 指定 StatUserDaily 模型表名
func (StatUserDaily) TableName() string {
	return tablePrefix + "stat_user_daily"
}

// InviteRechargeLog 业务库邀请充值分佣明细（aa_invite_recharge_log），主播统计累计分佣取数
type InviteRechargeLog struct {
	ID           int64     `gorm:"column:id;primarykey" json:"id"`
	UserID       int64     `gorm:"column:user_id" json:"user_id"`
	SubUserID    int64     `gorm:"column:sub_user_id" json:"sub_user_id"`
	RewardAmount float64   `gorm:"column:reward_amount" json:"reward_amount"`
	CreateTime   time.Time `gorm:"column:create_time" json:"create_time"`
}

// TableName 指定 InviteRechargeLog 模型表名
func (InviteRechargeLog) TableName() string {
	return tablePrefix + "invite_recharge_log"
}
