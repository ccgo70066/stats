package model

import "time"

// PromotionAgentWithdraw 代理收益提现单
// 结构与业务员提现单 PromotionWithdraw 对齐，只是把提现主体换成代理：
// 收款信息为后台代操作申请时的快照（银行卡取 payee_name / account / bank_name，钱包取 currency / address，
// 平台币取 user_id / user_nickname）；
// company_id / company_name / promoter_id / promoter_name / agent_name 同样取自申请时的代理归属，
// 后台按 ID 做数据权限过滤、按名称做展示，两者口径一致不随代理改绑漂移
type PromotionAgentWithdraw struct {
	ID             uint            `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	WithdrawNo     string          `gorm:"comment:提现单号;type:varchar(64);not null;default:'';uniqueIndex:uk_agent_withdraw_no" json:"withdraw_no"`
	AgentID        int64           `gorm:"comment:代理;type:bigint;not null;default:0;index" json:"agent_id"`
	PromotionAgent *PromotionAgent `gorm:"foreignKey:AgentID;references:ID" json:"promotion_agent,omitempty"`
	AgentName      string          `gorm:"comment:代理名称;type:varchar(255);not null;default:''" json:"agent_name"`
	CompanyID      int64           `gorm:"comment:公司;type:bigint;not null;default:0;index" json:"company_id"`
	CompanyName    string          `gorm:"comment:公司名称;type:varchar(255);not null;default:''" json:"company_name"`
	PromoterID     int64           `gorm:"comment:业务部门;type:bigint;not null;default:0;index" json:"promoter_id"`
	PromoterName   string          `gorm:"comment:业务部门名称;type:varchar(255);not null;default:''" json:"promoter_name"`
	Type           string          `gorm:"comment:提现方式:bank=银行卡,wallet=钱包,coin=平台币;type:varchar(16);not null;default:''" json:"type"`
	Amount         float64         `gorm:"comment:申请金额;type:decimal(20,2);not null;default:0.00" json:"amount"`
	Fee            float64         `gorm:"comment:手续费;type:decimal(20,2);not null;default:0.00" json:"fee"`
	RealAmount     float64         `gorm:"comment:实际到账金额;type:decimal(20,2);not null;default:0.00" json:"real_amount"`
	PayeeName      string          `gorm:"comment:收款人姓名;type:varchar(255);not null;default:''" json:"payee_name"`
	Account        string          `gorm:"comment:收款账号;type:varchar(255);not null;default:''" json:"account"`
	BankName       string          `gorm:"comment:收款银行名称;type:varchar(255);not null;default:''" json:"bank_name"`
	Currency       string          `gorm:"comment:币种;type:varchar(32);not null;default:''" json:"currency"`
	Address        string          `gorm:"comment:交易地址;type:varchar(255);not null;default:''" json:"address"`
	UserID         int64           `gorm:"comment:平台币到账用户;type:bigint;not null;default:0" json:"user_id"`
	UserNickname   string          `gorm:"comment:平台币到账用户昵称;type:varchar(80);not null;default:''" json:"user_nickname"`
	Status         int8            `gorm:"comment:状态:0=待审核,1=已到账,2=已驳回,3=到账异常,4=处理中;type:tinyint;not null;default:0;index" json:"status"`
	AuditFree      bool            `gorm:"comment:是否免审核:0=否,1=是;type:tinyint(1);not null;default:0" json:"audit_free"`
	Memo           string          `gorm:"comment:申请备注;type:varchar(255);not null;default:''" json:"memo"`
	AuditRemark    string          `gorm:"comment:审核备注;type:varchar(255);not null;default:''" json:"audit_remark"`
	AdminID        int64           `gorm:"comment:审核人;type:bigint;not null;default:0;index" json:"admin_id"`
	Admin          *Admin          `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	AuditedAt      *time.Time      `gorm:"comment:审核时间;type:datetime(3)" json:"audited_at"`
	CreatedAt      *time.Time      `gorm:"comment:申请时间;type:datetime(3);index" json:"created_at"`
	UpdatedAt      *time.Time      `gorm:"comment:更新时间;type:datetime(3)" json:"updated_at"`
}

// TableName 指定 PromotionAgentWithdraw 模型表名
func (PromotionAgentWithdraw) TableName() string {
	return "promotion_agent_withdraw"
}
