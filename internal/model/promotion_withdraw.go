package model

import "time"

// 提现方式枚举：银行卡、钱包、平台币
// bank / wallet 与业务员收款账号表的 type 取值一致，coin 为业务库用户的平台币（钻石）
const (
	WithdrawTypeBank   = "bank"   // 银行卡
	WithdrawTypeWallet = "wallet" // 钱包
	WithdrawTypeCoin   = "coin"   // 平台币
)

// 提现单状态枚举
// 申请时即冻结扣减业务员余额，故驳回需原额退回；
// 平台币到账需写业务库，跨库无法与主库同事务，失败落「到账异常」待后台重发；
// 「处理中」为执行资金动作前的占位态，使同一单的并发审核在主库行锁上串行化，
// 仅进程崩溃 / 请求超时会留下悬挂的处理中单，超时后可被重新接手
const (
	WithdrawStatusPending    = 0 // 待审核
	WithdrawStatusPaid       = 1 // 已到账
	WithdrawStatusReject     = 2 // 已驳回
	WithdrawStatusFailed     = 3 // 到账异常（平台币加币失败，可重发到账）
	WithdrawStatusProcessing = 4 // 处理中（已占位，正在发放平台币或等待打款确认）
)

// PromotionWithdraw 业务员推广提现单
// 收款信息为申请时的快照（银行卡取 payee_name / account / bank_name，钱包取 currency / address，
// 平台币取 user_id / user_nickname），后续业务员改动收款账号不影响历史单据；
// company_id / company_name / promoter_id / promoter_name / channel_name 同样取自申请时的业务员归属，
// 后台按 ID 做数据权限过滤、按名称做展示，两者口径一致不随业务员改绑漂移
type PromotionWithdraw struct {
	ID               uint              `gorm:"comment:ID;type:bigint;primarykey;autoIncrement" json:"id"`
	WithdrawNo       string            `gorm:"comment:提现单号;type:varchar(64);not null;default:'';uniqueIndex:uk_withdraw_no" json:"withdraw_no"`
	ChannelID        int64             `gorm:"comment:业务员;type:bigint;not null;default:0;index" json:"channel_id"`
	PromotionChannel *PromotionChannel `gorm:"foreignKey:ChannelID;references:ID" json:"promotion_channel,omitempty"`
	ChannelName      string            `gorm:"comment:业务员名称;type:varchar(255);not null;default:''" json:"channel_name"`
	CompanyID        int64             `gorm:"comment:公司;type:bigint;not null;default:0;index" json:"company_id"`
	CompanyName      string            `gorm:"comment:公司名称;type:varchar(255);not null;default:''" json:"company_name"`
	PromoterID       int64             `gorm:"comment:业务部门;type:bigint;not null;default:0;index" json:"promoter_id"`
	PromoterName     string            `gorm:"comment:业务部门名称;type:varchar(255);not null;default:''" json:"promoter_name"`
	Type             string            `gorm:"comment:提现方式:bank=银行卡,wallet=钱包,coin=平台币;type:varchar(16);not null;default:''" json:"type"`
	Amount           float64           `gorm:"comment:申请金额;type:decimal(20,2);not null;default:0.00" json:"amount"`
	Fee              float64           `gorm:"comment:手续费;type:decimal(20,2);not null;default:0.00" json:"fee"`
	RealAmount       float64           `gorm:"comment:实际到账金额;type:decimal(20,2);not null;default:0.00" json:"real_amount"`
	PayeeName        string            `gorm:"comment:收款人姓名;type:varchar(255);not null;default:''" json:"payee_name"`
	Account          string            `gorm:"comment:收款账号;type:varchar(255);not null;default:''" json:"account"`
	BankName         string            `gorm:"comment:收款银行名称;type:varchar(255);not null;default:''" json:"bank_name"`
	Currency         string            `gorm:"comment:币种;type:varchar(32);not null;default:''" json:"currency"`
	Address          string            `gorm:"comment:交易地址;type:varchar(255);not null;default:''" json:"address"`
	UserID           int64             `gorm:"comment:平台币到账用户;type:bigint;not null;default:0" json:"user_id"`
	UserNickname     string            `gorm:"comment:平台币到账用户昵称;type:varchar(80);not null;default:''" json:"user_nickname"`
	Status           int8              `gorm:"comment:状态:0=待审核,1=已到账,2=已驳回,3=到账异常,4=处理中;type:tinyint;not null;default:0;index" json:"status"`
	AuditFree        bool              `gorm:"comment:是否免审核:0=否,1=是;type:tinyint(1);not null;default:0" json:"audit_free"`
	Memo             string            `gorm:"comment:申请备注;type:varchar(255);not null;default:''" json:"memo"`
	AuditRemark      string            `gorm:"comment:审核备注;type:varchar(255);not null;default:''" json:"audit_remark"`
	AdminID          int64             `gorm:"comment:审核人;type:bigint;not null;default:0;index" json:"admin_id"`
	Admin            *Admin            `gorm:"foreignKey:AdminID;references:ID" json:"admin,omitempty"`
	AuditedAt        *time.Time        `gorm:"comment:审核时间;type:datetime(3)" json:"audited_at"`
	CreatedAt        *time.Time        `gorm:"comment:申请时间;type:datetime(3);index" json:"created_at"`
	UpdatedAt        *time.Time        `gorm:"comment:更新时间;type:datetime(3)" json:"updated_at"`
}

// TableName 指定 PromotionWithdraw 模型表名
func (PromotionWithdraw) TableName() string {
	return "promotion_withdraw"
}
