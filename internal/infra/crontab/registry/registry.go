// Package registry 定时任务登记表。
// 业务侧只把「任务标识 + cron 表达式 + 构造方式」登记进来，由启动入口在基础设施就绪后
// 统一装配到调度器，从而避免基础设施包反向依赖业务包。
//
// 与路由登记表 internal/router/registry 同构：任务声明子包只 import 本包，
// 不 import 清单包 internal/job/schedule，否则会与清单的空白导入成环。
package registry

import (
	"context"
	"fmt"
	"log"
)

// Job 任务执行入口，ctx 由调度触发方传入
type Job func(ctx context.Context) error

// Task 一个已登记的定时任务
// Build 必须延迟构造：init() 阶段数据库尚未初始化，仓储 / 服务实例只能在装配时创建
type Task struct {
	Name  string              // 任务标识，用于日志与后续按标识查找（如对接任务表）
	Spec  string              // cron 表达式，含秒的 6 段格式，如 "1 0 0 * * *" 表示每日 0 点 0 分 1 秒
	Build func() (Job, error) // 构造任务执行体
}

// Tasks 已登记的定时任务列表，由各任务声明包通过 init() 填充
var Tasks []Task

// Add 任务声明包在 init() 中调用，把任务登记进来
func Add(t Task) {
	Tasks = append(Tasks, t)
}

// Registrar 登记任务所需的最小能力，*crontab.Scheduler 天然满足
// 用接口而非直接引入调度器包，保证本包不依赖任何基础设施与业务包
type Registrar interface {
	AddFunc(spec string, job func()) error
}

// Setup 依次构造任务并登记到调度器，须在配置 / 数据库初始化之后、调度器启动之前调用
func Setup(r Registrar) error {
	for _, t := range Tasks {
		job, err := t.Build()
		if err != nil {
			return fmt.Errorf("build crontab job %s: %w", t.Name, err)
		}
		if err := r.AddFunc(t.Spec, run(t.Name, job)); err != nil {
			return fmt.Errorf("register crontab job %s(%s): %w", t.Name, t.Spec, err)
		}
	}
	return nil
}

// run 把任务包装成调度器可接受的无参函数：统一后台上下文、异常恢复与失败日志
// robfig/cron 不会 recover 任务内的 panic，凌晨任务失败不应终止进程，故在此兜住并落日志
func run(name string, job Job) func() {
	return func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("crontab: 任务 %s 执行 panic: %v", name, r)
			}
		}()
		if err := job(context.Background()); err != nil {
			log.Printf("crontab: 任务 %s 执行失败: %v", name, err)
		}
	}
}
