package dto

// OperationAccumulateMessage 运营统计累加消息体
// 由外部生产者投递到队列，消费者按「业务员编码 + 日期」定位运营统计行并累加各项指标
// 日期格式约定为 2006-01-02，各指标缺省时按零值累加（即不改变原值）
type OperationAccumulateMessage struct {
	ChannelCode string  `json:"channel_code"` // 业务员编码（业务员编码）
	Date        string  `json:"date"`         // 日期，格式 2006-01-02
	Count       int     `json:"count"`        // 新增人数
	Paid        int     `json:"paid"`         // 新增付费
	Share       int     `json:"share"`        // 新增裂变
	Active      int     `json:"active"`       // 新增活跃用户
	Amount      float64 `json:"amount"`       // 新增充值金额
	AgentID     int64   `json:"agent_id"`     // 代理 ID，非 0 且 Count 非 0 时同步累加代理累计人数（total_count）
}
