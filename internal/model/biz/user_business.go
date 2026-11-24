package biz

// AnchorPowers 主播功能权限，对应 aa_user_business 的主播设置列
// 开关列取值 1=开启、0=关闭；档位与出红列存放序号，0 表示未设置
// 匿名嵌入 UserBusiness，字段平铺于同一张表
type AnchorPowers struct {
	BaseBoxPower      int `gorm:"column:base_box_power" json:"base_box_power"`           // 开箱功能
	BoxPlayLevel      int `gorm:"column:box_play_level" json:"box_play_level"`           // 开箱出红档位（第一至第五档，上浮出红率）
	BoxPlayLevel2     int `gorm:"column:box_play_level2" json:"box_play_level2"`         // 开箱出金档位（第一至第五档）
	BoxPlayLevel3     int `gorm:"column:box_play_level3" json:"box_play_level3"`         // 开箱出紫档位（第一至第五档）
	BattlePower       int `gorm:"column:battle_power" json:"battle_power"`               // 对战功能
	BattleLevel       int `gorm:"column:battle_level" json:"battle_level"`               // 对战出红档位（第一至第五档，上浮出红率）
	BattleLevel2      int `gorm:"column:battle_level2" json:"battle_level2"`             // 对战出金档位（第一至第五档）
	BattleLevel3      int `gorm:"column:battle_level3" json:"battle_level3"`             // 对战出紫档位（第一至第五档）
	BoxBottomPower    int `gorm:"column:box_bottom_power" json:"box_bottom_power"`       // 开箱不走沉底
	BattleBottomPower int `gorm:"column:battle_bottom_power" json:"battle_bottom_power"` // 对战不走沉底
	AmountLevel       int `gorm:"column:amount_level" json:"amount_level"`               // 出红功能（每 N 次必出红）
	RollPower         int `gorm:"column:roll_power" json:"roll_power"`                   // ROLL 房功能
	RecoveryPower     int `gorm:"column:recovery_power" json:"recovery_power"`           // 取回功能
}

// 档位与出红列的合法上限，超限值将被收敛为上限
const (
	MaxTierLevel = 5  // 开箱 / 对战档位最高第五档
	MaxRedLevel  = 10 // 出红功能最高每 10 次必出红
)

// DefaultAnchorPowers 返回新主播的默认权限：功能开关全开（不走沉底与取回除外），档位与出红均未设置
func DefaultAnchorPowers() AnchorPowers {
	return AnchorPowers{
		BaseBoxPower:      1,
		BattlePower:       1,
		BoxBottomPower:    0,
		BattleBottomPower: 0,
		RollPower:         1,
		RecoveryPower:     0,
	}
}

// Normalize 收敛权限取值：开关列非 1 一律视为关闭，档位与出红列限定在 0 至各自上限（0 表示未设置）
func (p AnchorPowers) Normalize() AnchorPowers {
	binary := func(v int) int {
		if v == 1 {
			return 1
		}
		return 0
	}
	clamp := func(v, max int) int {
		if v < 0 {
			return 0
		}
		if v > max {
			return max
		}
		return v
	}

	p.BaseBoxPower = binary(p.BaseBoxPower)
	p.BattlePower = binary(p.BattlePower)
	p.BoxBottomPower = binary(p.BoxBottomPower)
	p.BattleBottomPower = binary(p.BattleBottomPower)
	p.RollPower = binary(p.RollPower)
	p.RecoveryPower = binary(p.RecoveryPower)

	p.BoxPlayLevel = clamp(p.BoxPlayLevel, MaxTierLevel)
	p.BoxPlayLevel2 = clamp(p.BoxPlayLevel2, MaxTierLevel)
	p.BoxPlayLevel3 = clamp(p.BoxPlayLevel3, MaxTierLevel)
	p.BattleLevel = clamp(p.BattleLevel, MaxTierLevel)
	p.BattleLevel2 = clamp(p.BattleLevel2, MaxTierLevel)
	p.BattleLevel3 = clamp(p.BattleLevel3, MaxTierLevel)
	p.AmountLevel = clamp(p.AmountLevel, MaxRedLevel)
	return p
}

// ColumnValues 返回权限字段对应的「数据库列名 → 值」映射，供按列更新使用
// 显式列名映射可让值为 0（关闭 / 未设置）的字段同样被更新，避免结构体更新跳过零值
func (p AnchorPowers) ColumnValues() map[string]any {
	return map[string]any{
		"base_box_power":      p.BaseBoxPower,
		"box_play_level":      p.BoxPlayLevel,
		"box_play_level2":     p.BoxPlayLevel2,
		"box_play_level3":     p.BoxPlayLevel3,
		"battle_power":        p.BattlePower,
		"battle_level":        p.BattleLevel,
		"battle_level2":       p.BattleLevel2,
		"battle_level3":       p.BattleLevel3,
		"box_bottom_power":    p.BoxBottomPower,
		"battle_bottom_power": p.BattleBottomPower,
		"amount_level":        p.AmountLevel,
		"roll_power":          p.RollPower,
		"recovery_power":      p.RecoveryPower,
	}
}

// UserBusiness 业务库用户扩展表，主键即用户 ID（与 User 一对一，非自增）
type UserBusiness struct {
	ID            uint    `gorm:"column:id;primarykey" json:"id"`
	Amount        float64 `gorm:"column:amount" json:"amount"`                 // 钻石（余额）
	MallAmount    float64 `gorm:"column:mall_amount" json:"mall_amount"`       // 商城余额
	TotalRecharge float64 `gorm:"column:total_recharge" json:"total_recharge"` // 历史总充值
	PunishAmount  float64 `gorm:"column:punish_amount" json:"punish_amount"`   // 惩罚累计
	AnchorPowers
}

// TableName 指定 UserBusiness 模型表名
func (UserBusiness) TableName() string {
	return tablePrefix + "user_business"
}
