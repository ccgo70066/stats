package dto

import (
	"time"

	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
)

// UserRow 业务用户列表行
// 由业务库 aa_user 联查 aa_user_business 得到余额与累计充值，
// 业务员 / 业务部门 / 公司 取自主库推广数据，在服务层按业务员编码批量补全
type UserRow struct {
	ID            uint    `json:"id"`
	Nickname      string  `json:"nickname"`
	Avatar        string  `json:"avatar"`
	Type          int     `json:"type"`
	AgentID       int64   `json:"-"`             // 业务库 aa_user.agent_id（指向主库 promotion_agent.id），仅供服务层跨库补全不外抛
	IsAgent       int     `json:"-"`             // 业务库 aa_user.is_agent（1=代理），仅供服务端判定代理用户，不外抛
	AgentUserID   int64   `json:"agent_user_id"` // 所属代理用户ID：按 AgentID 到主库 promotion_agent.user_id 补全，0 表示无代理
	IsAgentUser   bool    `json:"is_agent_user"` // 代理用户：aa_user.is_agent=1，前端按此将 ID 显示为橘色
	Status        int     `json:"status"`
	Country       string  `json:"country"` // 国家名称（中文）：按 aa_user.country_id 关联 aa_country_all.name_zh 查出，无国家时为空
	ChannelCode   string  `json:"channel_code"`
	TotalRecharge float64 `json:"total_recharge"`
	Balance       float64 `json:"balance"`
	// RecoveryTotal 取回金额 = 取回订单（aa_goods_recovery status∈{3,12} 的 sum(purchase_price)）
	RecoveryTotal float64   `json:"recovery_total"`
	JoinTime      time.Time `json:"join_time"`
	LoginTime     time.Time `json:"login_time"`

	// PromotionInfo 业务员 / 业务部门 / 公司，服务层跨库补全
	PromotionInfo

	// AnchorPowers 主播设置列，随列表一并查出，供「设置主播」弹窗回显当前的开关与档位
	biz.AnchorPowers
}

// UserSetAnchorRequest 设置主播请求，可同时调整主播功能权限
type UserSetAnchorRequest struct {
	Powers biz.AnchorPowers `json:"powers"`
}

// 奖惩操作类型（UserBalanceRequest.Type）
const (
	BalanceOpReward   = 1 // 奖励（默认，仅增加余额并写资金明细）
	BalanceOpPunish   = 2 // 惩罚（扣减余额并写资金明细）
	BalanceOpRecharge = 3 // 后台充值（不改余额，仅生成充值订单并投递队列由业务系统入账）
)

// UserBalanceRequest 奖励 / 惩罚 / 后台充值请求，金额均为正数，方向由操作类型决定
type UserBalanceRequest struct {
	Amount  float64 `json:"amount" binding:"required,gt=0"`
	Comment string  `json:"comment" binding:"required,max=200"`
	Type    int     `json:"type"` // 操作类型，零值按奖励处理，仅 reward 接口接受后台充值
}

// DashboardSummary 控制台 KPI 汇总，仅统计普通用户（type=1），主播 / robot 等内部账号不计；
// 充值仅计支付成功（status=1）的订单，「今日新增」按注册时间归入当日，「今日充值」按订单创建时间归入当日
type DashboardSummary struct {
	TotalUsers    int64   `json:"total_users"`
	TodayNewUsers int64   `json:"today_new_users"`
	TotalRecharge float64 `json:"total_recharge"`
	TodayRecharge float64 `json:"today_recharge"`
}

// UserBanRequest 封禁 / 解封请求
type UserBanRequest struct {
	Banned bool `json:"banned"`
}

// UserUpdateChannelRequest 修改用户所属业务员请求
type UserUpdateChannelRequest struct {
	ChannelID uint `json:"channel_id" binding:"required"` // 目标业务员 ID（promotion_channel.id），须在当前管理员数据权限可见范围内
	AgentID   uint `json:"agent_id"`                      // 可选，目标代理 ID（promotion_agent.id）；0 表示不变更代理绑定，非 0 时须启用且归属所选业务员
}
