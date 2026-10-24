package airx

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// LockFile 暂停 air 热重载构建所用的锁文件（相对项目根目录）。
//
// 置于 tmp 下：该目录已被 .air.toml 的 exclude_dir 排除，增删它本身不会触发额外重建。
const LockFile = "tmp/air.pause"

// Pause 创建锁文件以暂停 air 热重载构建，暂停期间写入代码不会触发重编译重启。
//
// 锁文件内记录当前进程 PID，供 WaitResume 判断持有者是否已退出，避免进程异常终止后残留死锁。
// 相比向 air 进程发送 SIGSTOP，本方式不会把前台的 air 挤到后台，终端 Ctrl+C 仍可正常停止服务。
func Pause() {
	_ = os.MkdirAll(filepath.Dir(LockFile), 0o755)
	_ = os.WriteFile(LockFile, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

// Resume 删除锁文件以恢复 air 热重载构建。
func Resume() {
	_ = os.Remove(LockFile)
}

// WaitResume 阻塞等待锁文件解除，供 air 构建命令在编译前调用（见 .air.toml 的 build.cmd）。
//
// 若锁文件不存在则立即返回；若持有锁的进程已退出，则视为残留并清理后返回，避免构建被永久阻塞。
func WaitResume(interval time.Duration) {
	if interval <= 0 {
		interval = 200 * time.Millisecond
	}
	for {
		data, err := os.ReadFile(LockFile)
		if err != nil {
			// 锁文件不存在（未暂停或已恢复）
			return
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if convErr != nil || !processAlive(pid) {
			// 锁文件损坏或持有进程已退出，清理残留锁后放行
			Resume()
			return
		}
		time.Sleep(interval)
	}
}
