package biz

import "time"

// StatAgentDaily 业务库代理每日事实表（aa_stat_agent_daily），由主后台统计任务产出与覆写
// 推广后台仅在新增代理时补建统计日基线行（下级总数按主后台口径计算，其余指标取库默认零值、finalized_at 留空），
// 使新代理当天即出现在主后台代理统计中，真值由主后台小时级任务刷新；此处只声明补建行涉及的列
type StatAgentDaily struct {
	ID            uint      `gorm:"column:id;primarykey" json:"id"`
	AgentID       int64     `gorm:"column:agent_id" json:"agent_id"`
	StatDate      time.Time `gorm:"column:stat_date" json:"stat_date"`
	SubTotalCount int64     `gorm:"column:sub_total_count" json:"sub_total_count"`
}

// TableName 指定 StatAgentDaily 模型表名
func (StatAgentDaily) TableName() string {
	return tablePrefix + "stat_agent_daily"
}
