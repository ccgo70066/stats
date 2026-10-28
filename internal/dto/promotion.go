package dto

// ChannelSetScoreRequest 设置渠道经验请求参数
type ChannelSetScoreRequest struct {
	LevelID uint   `json:"level_id" binding:"required"`     // 目标等级 ID，以该等级的充值门槛作为渠道经验值
	Memo    string `json:"memo" binding:"required,max=255"` // 调整原因，必填并记入积分变动日志
}
