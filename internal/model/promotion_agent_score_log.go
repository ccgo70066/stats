package model

// PromotionAgentScoreLog 代理积分变动
type PromotionAgentScoreLog struct {
	ID             uint            `gorm:"type:bigint;primarykey;autoIncrement" json:"id"`
	AgentID        int64           `gorm:"comment:代理;type:bigint;not null;default:0;index:idx_promotion_agent_score_log_agent_id_createtime,priority:1" json:"agent_id"`
	PromotionAgent *PromotionAgent `gorm:"foreignKey:AgentID;references:ID" json:"promotion_agent,omitempty"`
	Score          float64         `gorm:"comment:变更积分;type:decimal(20,2);not null;default:0.00" json:"score"`
	Before         float64         `gorm:"comment:变更前积分;type:decimal(20,2);not null;default:0.00" json:"before"`
	After          float64         `gorm:"comment:变更后积分;type:decimal(20,2);not null;default:0.00" json:"after"`
	Memo           *string         `gorm:"comment:备注;type:varchar(255);default:''" json:"memo"`
	AdminID        *int64          `gorm:"comment:操作人;type:bigint;default:0;index" json:"admin_id"`
	Admin          *Admin          `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	Createtime     *int64          `gorm:"comment:创建时间;type:bigint;index:idx_promotion_agent_score_log_agent_id_createtime,priority:2" json:"createtime"`
}

// TableName 指定 PromotionAgentScoreLog 模型表名
func (PromotionAgentScoreLog) TableName() string {
	return "promotion_agent_score_log"
}
