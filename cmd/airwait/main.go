// 命令 airwait 在 air 构建前等待热重载锁解除。
//
// CRUD 生成/删除代码期间会调用 airx.Pause() 创建锁文件（见 pkg/airx），
// 本命令被 .air.toml 的 build.cmd 前置调用，检测到锁存在则阻塞，
// 直到 airx.Resume() 删除锁文件后才放行后续 go build，从而避免生成过程中被热重启打断。
//
// 之所以用锁文件而非向 air 进程发送 SIGSTOP：SIGSTOP 会把前台的 air 挤到后台，
// 导致终端 Ctrl+C 无法停止服务；锁文件方式下 air 始终正常运行在前台。
package main

import (
	"os"
	"time"

	"github.com/ai-go-hub/ai-go-admin/pkg/airx"
)

func main() {
	if _, err := os.Stat(airx.LockFile); err == nil {
		// 仅提示一次，避免轮询期间刷屏
		os.Stderr.WriteString("airwait: 检测到热重载锁，暂停构建直至生成完成...\n")
	}
	airx.WaitResume(200 * time.Millisecond)
}
