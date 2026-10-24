//go:build windows

package airx

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// AirPID 沿当前进程的父进程链向上查找 air.exe，返回其 PID
//
// Windows 下 os.Getppid() 不可靠（InheritedFromUniqueProcessId 可能为 0 或非 air），
// 故通过 Toolhelp32 快照遍历进程树定位 air 祖先
func AirPID() (int, bool) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(snapshot)

	parents := make(map[uint32]uint32)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		parents[entry.ProcessID] = entry.ParentProcessID
	}

	for cur := uint32(os.Getpid()); ; {
		if isAirProcess(int(cur)) {
			return int(cur), true
		}
		parent, ok := parents[cur]
		if !ok || parent == 0 || parent == cur {
			return 0, false
		}
		cur = parent
	}
}

// isAirProcess 判断进程是否为 air.exe
func isAirProcess(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)

	var buf [windows.MAX_PATH]uint16
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return false
	}
	return strings.EqualFold(filepath.Base(windows.UTF16ToString(buf[:size])), "air.exe")
}

// stillActive 是 GetExitCodeProcess 对仍在运行进程返回的退出码（STILL_ACTIVE，值 259）
const stillActive = 259

// processAlive 判断指定 PID 的进程是否仍存活
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)

	var code uint32
	if err := windows.GetExitCodeProcess(handle, &code); err != nil {
		return false
	}
	return code == stillActive
}
