// Package crontab 提供基于 github.com/robfig/cron/v3 的轻量级代码定时任务调度器。
// 任务在代码中静态注册，随服务启动而运行，不依赖数据库配置。
package crontab

import (
	"sync"

	"github.com/robfig/cron/v3"
)

// Scheduler 定时任务调度器，封装 cron.Cron 并持有已注册任务
type Scheduler struct {
	cron *cron.Cron
}

// register 集中注册所有内置定时任务
// 使用 cron.WithSeconds() 支持秒级（6 段）表达式
func (s *Scheduler) register() {
	// 每秒执行一次：向 debug_log 表写入一条日志
	//if _, err := s.cron.AddFunc("@every 1s", func() {
	//	writeDebugLog(context.Background())
	//}); err != nil {
	//	log.Printf("crontab: 注册 writeDebugLog 任务失败: %v", err)
	//}
	//if _, err := s.cron.AddFunc("*/2 * * * * *", func() {
	//	util.DebugLog(context.Background(), "定时任务调试日志", time.Now().Format("2006-01-02 15:04:05"), "由定时任务每秒写入的一条调试日志")
	//}); err != nil {
	//	log.Printf("crontab: 注册 writeDebugLog 任务失败: %v", err)
	//}
}

// Start 注册全部内置任务并启动调度器
func (s *Scheduler) Start() {
	s.register()
	s.cron.Start()
}

// Stop 优雅停止调度器，等待正在执行的任务结束
func (s *Scheduler) Stop() {
	ctx := s.cron.Stop()
	<-ctx.Done()
}

// ==================== 全局单例 ====================

var (
	instance *Scheduler
	once     sync.Once
)

// Manager 返回全局定时任务调度器实例，首次调用时自动初始化
func Manager() *Scheduler {
	once.Do(func() {
		instance = &Scheduler{
			cron: cron.New(cron.WithSeconds()),
		}
	})
	return instance
}
