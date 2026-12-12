package stats

import (
	"github.com/ai-go-hub/ai-go-admin/internal/infra/database"
	"github.com/ai-go-hub/ai-go-admin/internal/model/biz"
	"github.com/ai-go-hub/ai-go-admin/internal/repository"
)

// ReportExtraDBName 推广后台报表数据所在的额外数据库实例名（业务库 csgo）
const ReportExtraDBName = "mysql_one"

// StatReportRepository 业务库用户日统计宽表（aa_stat_user_daily）只读仓储，
// 经营日报 / 用户统计 / 主播统计共用；聚合 SQL 在服务层按日或按用户分组构建
type StatReportRepository struct {
	*repository.Repository[biz.StatUserDaily]
}

// NewStatReportRepository 创建统计宽表仓储实例（挂业务库连接）
func NewStatReportRepository() *StatReportRepository {
	return &StatReportRepository{
		Repository: repository.NewRepository[biz.StatUserDaily](
			repository.WithDB(database.ExtraDB(ReportExtraDBName)),
		),
	}
}

// 剔除主播互补对条件（与主后台 StatMetric 同源，别名：宽表 d、aa_user u）：
// 查询须 LEFT JOIN aa_user u ON u.id = d.user_id，条件放 WHERE / CASE，不能放 JOIN ON
const (
	// UserRowCond 用户侧行条件：剔除主播行，当前主播转自播前的行仍属用户侧
	UserRowCond = "d.`user_type` <> 2 AND (IFNULL(u.`type`, 1) <> 2 OR u.`anchor_time` IS NULL OR d.`stat_date` < DATE(u.`anchor_time`))"
	// AnchorRowCond 主播侧行条件：与用户侧互补，行身份为主播或当前主播转正当日及以后的行
	AnchorRowCond = "(d.`user_type` = 2 OR (IFNULL(u.`type`, 1) = 2 AND u.`anchor_time` IS NOT NULL AND d.`stat_date` >= DATE(u.`anchor_time`)))"
	// BotCond 排除机器人（普通用户/主播之外的内部账号）
	BotCond = "IFNULL(u.`type`, 1) NOT IN (3, 4)"
)
