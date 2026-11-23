package serve

import (
	"fmt"

	"github.com/ai-go-hub/ai-go-admin/internal/infra/crontab"
	"github.com/ai-go-hub/ai-go-admin/internal/job/schedule"
)

// registerCrontabs 把各业务域登记的定时任务装配到调度器，须在数据库初始化之后、调度器启动之前调用
func registerCrontabs() error {
	if err := schedule.Setup(crontab.Manager()); err != nil {
		return fmt.Errorf("assemble crontab jobs: %w", err)
	}
	return nil
}
