package dto

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
)

// AgentSession 代理端会话信息，由代理认证中间件注入到请求上下文
// 代理信息沿用 *model.PromotionAgent 并非 DTO，与 AdminSession 口径一致
type AgentSession struct {
	*model.PromotionAgent
	Token string `json:"token"`
}

// AgentLoginRequest 代理端三方登录请求，openid 为三方账号标识，
// openid_response 为三方回调透传参数（暂不参与校验）
type AgentLoginRequest struct {
	OpenID         string `json:"openid" binding:"required" example:"7d1d8f00abcdef12"` // 三方 openid（业务库 aa_user_third.openid）
	OpenIDResponse string `json:"openid_response"`                                      // 三方响应透传参数，暂不校验
}

// AgentLoginResponse 代理端登录响应，前端持 Token 以后请求走 Authorization: Bearer
// Nickname / Avatar 取自绑定 openid 的平台用户（aa_user），用户行缺失时为空
type AgentLoginResponse struct {
	Token     string `json:"token"`
	ExpiredAt string `json:"expired_at"`
	Nickname  string `json:"nickname"`
	Avatar    string `json:"avatar"`
}

// AgentSwitchLangRequest 代理端切换语言请求，Lang 为界面语言标识（与前端 LangKey 口径一致）
type AgentSwitchLangRequest struct {
	Lang string `json:"lang" binding:"required,oneof=en ru de es pt" example:"en"`
}

// AgentProfile 代理资料（代理中心首页），指针字段已归一为零值，便于前端直接消费
type AgentProfile struct {
	ID            uint    `json:"id"`
	Code          string  `json:"code"`
	ChannelName   string  `json:"channel_name"`
	LinkURL       string  `json:"link_url"`
	CompanyName   string  `json:"company_name"`
	PromoterName  string  `json:"promoter_name"`
	Level         int     `json:"level"`
	Balance       float64 `json:"balance"`
	Score         float64 `json:"score"`
	TotalAmount   float64 `json:"total_amount"`
	TotalRecharge float64 `json:"total_recharge"`
	TotalCount    int     `json:"total_count"`
	Status        bool    `json:"status"`
	CreatedAt     string  `json:"created_at"`
}

// AgentStats 代理统计（代理中心首页概览）：用户规模与收益 / 提现概况
type AgentStats struct {
	TodayNewUsers     int64   `json:"today_new_users"`     // 今日新增用户数（按 aa_user.join_time 自今日零点起）
	YesterdayNewUsers int64   `json:"yesterday_new_users"` // 昨日新增用户数
	TotalUsers        int64   `json:"total_users"`         // 名下总用户数（aa_user.agent_id 指向本代理）
	TotalIncome       float64 `json:"total_income"`        // 总收益（promotion_agent.total_amount）
	TotalWithdraw     float64 `json:"total_withdraw"`      // 总提现：已到账单据申请金额合计
	PendingWithdraw   float64 `json:"pending_withdraw"`    // 在途提现：待审核 / 到账异常 / 处理中单据申请金额合计
	Balance           float64 `json:"balance"`             // 当前可提现余额（promotion_agent.balance）
	Level             int     `json:"level"`               // 当前代理等级（promotion_agent.level）
	AmountRate        float64 `json:"amount_rate"`         // 配置表 amount_rate 的值，未配置或无法解析时按 0 下发
}

// ApiPageRequest 业务员端通用分页请求，排序与条件检索不对外放开
type ApiPageRequest struct {
	Page  int `json:"page" example:"1"`
	Limit int `json:"limit" example:"10"`
}

// WithdrawRule 业务员端提现须知：可提现余额与各项限额、免审核额度、已维护的收款账号
// 额度均取自推广配置，未配置时按零值下发（min_amount=0 表示不设下限，fee_rate=0 表示不收手续费，
// 免审核额度=0 表示该方式不免审核）
type WithdrawRule struct {
	Balance         float64                         `json:"balance"`           // 可提现余额
	MinAmount       float64                         `json:"min_amount"`        // 单笔最低提现金额
	FeeRate         float64                         `json:"fee_rate"`          // 手续费百分比
	AuditFreeAmount float64                         `json:"audit_free_amount"` // 银行卡 / 钱包免审核额度
	AuditFreeCoin   float64                         `json:"audit_free_coin"`   // 平台币免审核额度
	Payments        []model.PromotionChannelPayment `json:"payments"`          // 已维护的收款账号
	CoinUserID      int64                           `json:"coin_user_id"`      // 业务员绑定的平台用户 ID，0 表示未绑定
}

// WithdrawApplyRequest 业务员端提现申请请求
// type: bank=银行卡、wallet=钱包、coin=平台币；coin 的 user_id 可选，未提交时默认取代理绑定的平台用户（全量用户，限状态正常的普通用户与主播，不限归属），
// 用户 ID 仅本笔到账使用不落库；bank / wallet 随申请提交收款信息，服务端按 (代理, 方式) 落库并取快照，
// 未提交时回退使用已维护的收款账号（rule 接口回显的即最新落库信息）
type WithdrawApplyRequest struct {
	Type   string              `json:"type" binding:"required,oneof=bank wallet coin" example:"bank"`
	Amount float64             `json:"amount" binding:"required,gt=0" example:"100"`
	UserID int64               `json:"user_id" example:"100048"`
	Memo   string              `json:"memo" binding:"max=255"`
	Bank   *AgentPaymentBank   `json:"bank"`   // 银行卡收款信息，type=bank 时提交
	Wallet *AgentPaymentWallet `json:"wallet"` // 钱包收款信息，type=wallet 时提交
}

// WithdrawApplyResponse 提现申请结果，Status 口径与提现单一致（0=待审核,1=已到账,2=已驳回,3=到账异常,4=处理中）
type WithdrawApplyResponse struct {
	ID           uint    `json:"id"`
	WithdrawNo   string  `json:"withdraw_no"`
	Type         string  `json:"type"`
	Amount       float64 `json:"amount"`
	Fee          float64 `json:"fee"`
	RealAmount   float64 `json:"real_amount"`
	Status       int8    `json:"status"`
	AuditFree    bool    `json:"audit_free"`
	BalanceAfter float64 `json:"balance_after"`
	CreatedAt    string  `json:"created_at"`
}

// WithdrawListRequest 业务员端提现历史列表请求：分页 + 类型 / 状态 / 日期过滤，三项均可选（空值不过滤）
// type: bank=银行卡、wallet=钱包、coin=平台币；
// status: applying=申请中（待审核）、success=成功（已到账）、failed=失败（到账异常）、rejected=拒绝（已驳回）；
// date: current_month=当月、last_month=上一个月、recent_3months=近三月（含本月的三个自然月），区间按服务端本地时区计算
type WithdrawListRequest struct {
	ApiPageRequest
	Type   string `json:"type" binding:"omitempty,oneof=bank wallet coin" example:"bank"`
	Status string `json:"status" binding:"omitempty,oneof=applying success failed rejected" example:"applying"`
	Date   string `json:"date" binding:"omitempty,oneof=current_month last_month recent_3months" example:"current_month"`
}

// WithdrawUserSearchRequest 平台币提现的目标用户检索请求
type WithdrawUserSearchRequest struct {
	Keyword string `json:"keyword" binding:"required,min=1,max=80"`
}

// WithdrawUserOption 平台币提现可选目标用户，仅下发必要字段
type WithdrawUserOption struct {
	ID       uint   `json:"id"`
	Nickname string `json:"nickname"`
}
