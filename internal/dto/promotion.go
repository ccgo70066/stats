package dto

// ChannelSetScoreRequest 设置渠道经验请求参数
type ChannelSetScoreRequest struct {
	LevelID uint   `json:"level_id" binding:"required"`     // 目标等级 ID，以该等级的充值门槛作为渠道经验值
	Memo    string `json:"memo" binding:"required,max=255"` // 调整原因，必填并记入积分变动日志
}

// RechargeSettleMessage 渠道充值结算消息体
// 由外部生产者投递到队列，消费者按「渠道号 + 日期」累加运营统计的充值金额，
// 并为渠道结算收益与累计充值流水 / 经验
// 日期格式约定为 2006-01-02，金额可为负（如退款冲销）
type RechargeSettleMessage struct {
	ChannelCode string  `json:"channel_code"` // 渠道号（推广渠道编码）
	Date        string  `json:"date"`         // 日期，格式 2006-01-02
	Amount      float64 `json:"amount"`       // 新增充值金额
}
