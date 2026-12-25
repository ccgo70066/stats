package dto

import (
	"github.com/ai-go-hub/ai-go-admin/internal/model"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
)

// PromocodeRow 促销码列表行
// 取业务库 aa_payx_promocode 联查 aa_user 得到所属用户昵称与业务员编码，
// 业务员 / 业务部门 / 公司 取自主库推广数据，在服务层按业务员编码批量补全
type PromocodeRow struct {
	biz.PayxPromocode

	// Nickname 所属用户昵称，联查 aa_user 补出
	Nickname string `json:"nickname"`
	// ChannelCode 所属用户业务员编码，联查 aa_user 补出（数据权限过滤列，不随详情输出可忽略）
	ChannelCode string `json:"channel_code"`

	// PromotionInfo 业务员 / 业务部门 / 公司，服务层跨库补全
	PromotionInfo
}

// PromocodeFormRequest 促销码新增 / 编辑表单请求
// 仅暴露可编辑字段，use_count / total_amount 等由业务系统维护，不接受前端提交
type PromocodeFormRequest struct {
	UserID int     `json:"user_id" binding:"required"` // 所属用户 ID，须在当前管理员数据权限可见范围内
	Code   string  `json:"code" binding:"required,max=50"`
	Type   int     `json:"type" binding:"required,oneof=1 2"` // 1=比例，2=固定
	Value  float64 `json:"value" binding:"gte=0"`             // 数值：比例类型为百分数，受 promocode_max_limit 封顶；固定类型为金额
	Status int     `json:"status" binding:"oneof=0 1"`        // 1=启用，0=禁用
}

// ChannelSetScoreRequest 设置业务员经验请求参数
type ChannelSetScoreRequest struct {
	LevelID uint   `json:"level_id" binding:"required"`     // 目标等级 ID，以该等级的充值门槛作为业务员经验值
	Memo    string `json:"memo" binding:"required,max=255"` // 调整原因，必填并记入积分变动日志
}

// ChannelPaymentBank 银行卡收款信息：收款人姓名、收款账号、收款银行名称
type ChannelPaymentBank struct {
	PayeeName string `json:"payee_name"`
	Account   string `json:"account"`
	BankName  string `json:"bank_name"`
}

// ChannelPaymentWallet 钱包收款信息：币种（如 USDT）、交易地址
type ChannelPaymentWallet struct {
	Currency string `json:"currency"`
	Address  string `json:"address"`
}

// ChannelPaymentSaveRequest 保存业务员收款账号请求
// bank / wallet 任一为 nil 表示本次不改动该方式；非 nil 时按其内容新增或更新，
// 字段全部为空（trim 后）则删除该方式已存在的记录，实现每种方式最多一条
type ChannelPaymentSaveRequest struct {
	Bank   *ChannelPaymentBank   `json:"bank"`
	Wallet *ChannelPaymentWallet `json:"wallet"`
}

// AgentSetScoreRequest 设置代理经验请求参数，口径与业务员一致
type AgentSetScoreRequest struct {
	LevelID uint   `json:"level_id" binding:"required"`     // 目标等级 ID，以该等级的充值门槛作为代理经验值
	Memo    string `json:"memo" binding:"required,max=255"` // 调整原因，必填并记入积分变动日志
}

// AgentAddUserRequest 将业务库用户添加为代理请求
type AgentAddUserRequest struct {
	UserID        int64 `json:"user_id" binding:"required"`             // 目标用户 ID（aa_user.id），不得已是代理
	ChannelID     uint  `json:"channel_id" binding:"required"`          // 目标业务员 ID（promotion_channel.id），代理 code 与用户 channel_code 均改为其编码
	SetAnchor     bool  `json:"set_anchor"`                             // 是否同时设置为主播，false 时仅变更代理身份与所属业务员
	PromotionFrom int   `json:"promotion_from" binding:"oneof=0 1 2 3"` // 推广来源：1=主播侧，2=视频侧，3=社群侧，0=其它，写入 aa_user.promotion_from
}

// AgentPaymentBank 代理银行卡收款信息：收款人姓名、收款账号、收款银行名称
type AgentPaymentBank struct {
	PayeeName string `json:"payee_name"`
	Account   string `json:"account"`
	BankName  string `json:"bank_name"`
}

// AgentPaymentWallet 代理钱包收款信息：币种（如 USDT）、交易地址
type AgentPaymentWallet struct {
	Currency string `json:"currency"`
	Address  string `json:"address"`
}

// AgentPaymentSaveRequest 保存代理收款账号请求
// bank / wallet 任一为 nil 表示本次不改动该方式；非 nil 时按其内容新增或更新，
// 字段全部为空（trim 后）则删除该方式已存在的记录，实现每种方式最多一条
type AgentPaymentSaveRequest struct {
	Bank   *AgentPaymentBank   `json:"bank"`
	Wallet *AgentPaymentWallet `json:"wallet"`
}

// AgentWithdrawCreateRequest 后台代代理发起收益提现请求
// 与业务员端申请口径一致，但提现主体由后台管理员指定（agent_id），并须在管理员数据权限可见范围内；
// type: bank=银行卡、wallet=钱包、coin=平台币；bank / wallet 取该代理已维护的收款账号快照，
// coin 必须提交目标用户 ID（状态正常的普通用户或主播，不限归属）
type AgentWithdrawCreateRequest struct {
	AgentID uint    `json:"agent_id" binding:"required"`                    // 提现代理 ID
	Type    string  `json:"type" binding:"required,oneof=bank wallet coin"` // 提现方式
	Amount  float64 `json:"amount" binding:"required,gt=0"`                 // 申请金额
	UserID  int64   `json:"user_id"`                                        // 平台币到账用户 ID，仅 coin 方式使用
	Memo    string  `json:"memo" binding:"max=255"`                         // 申请备注
}

// AgentWithdrawRule 后台代操作提现须知：代理可提现余额与各项限额、免审核额度、已维护的收款账号
// 额度均取自推广配置，未配置时按零值下发（min_amount=0 表示不设下限，fee_rate=0 表示不收手续费，
// 免审核额度=0 表示该方式不免审核）；CoinUserID 为代理绑定的平台用户 ID，0 表示未绑定
type AgentWithdrawRule struct {
	AgentID         uint                          `json:"agent_id"`
	AgentName       string                        `json:"agent_name"`
	Balance         float64                       `json:"balance"`
	MinAmount       float64                       `json:"min_amount"`
	FeeRate         float64                       `json:"fee_rate"`
	AuditFreeAmount float64                       `json:"audit_free_amount"`
	AuditFreeCoin   float64                       `json:"audit_free_coin"`
	Payments        []model.PromotionAgentPayment `json:"payments"`
	CoinUserID      int64                         `json:"coin_user_id"`
}

// WithdrawAuditRequest 提现单审核请求
// action: approve=通过（银行卡 / 钱包直接置为已到账，平台币执行加币到账）；
// reject=驳回（冻结金额原路退回业务员余额）；retry=重发到账（仅平台币且状态为到账异常或处理中时可用）
// 驳回必须填写备注，通过 / 重发的备注可选
type WithdrawAuditRequest struct {
	Action string `json:"action" binding:"required,oneof=approve reject retry"`
	Remark string `json:"remark" binding:"max=255"`
}

// RechargeSettleMessage 业务员充值结算消息体
// 由外部生产者投递到队列，消费者按「业务员编码 + 日期」累加运营统计的充值金额，
// 并为业务员结算收益与累计充值流水 / 经验；agent_id 有值时同事务结算代理侧
// 日期格式约定为 2006-01-02，金额可为负（如退款冲销）
type RechargeSettleMessage struct {
	ChannelCode string  `json:"channel_code"` // 业务员编码（业务员编码）
	Date        string  `json:"date"`         // 日期，格式 2006-01-02
	Amount      float64 `json:"amount"`       // 新增充值金额
	AgentID     *int64  `json:"agent_id"`     // 代理标识（主键 id 或绑定用户 ID 均可），有值时同步结算代理收益与统计
}

// RechargeOrderMessage 后台充值订单消息体，由后台「奖惩-后台充值」投递到订单队列，
// 本项目不消费，由业务系统消费后为用户入账余额
// OrderNo 携带充值订单号（与 aa_payx_order.order_no 一致），Time 为下单时间，格式 2006-01-02 15:04:05
type RechargeOrderMessage struct {
	OrderNo string `json:"order_no"`
	Time    string `json:"time"`
}
