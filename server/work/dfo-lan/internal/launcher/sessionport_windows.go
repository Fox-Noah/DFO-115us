//go:build windows

package launcher

// sessionport_windows.go —— 监听归属判定的 Windows 执行层：netstat 取监听者 PID、
// 按 PID 读进程镜像。判定与解析逻辑在 portselect.go（可移植、可单测）。

import (
	"bytes"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const sessionCreateNoWindow = 0x08000000

// netstatListenerOwners 运行 netstat -ano，返回 wanted 端口段内 LISTENING 行的
// {pid: 端口列表}。子进程用 no-window 方式运行：本程序常由无控制台的父进程拉起，
// 避免闪窗。
func netstatListenerOwners(ports []int) (map[uint32][]int, error) {
	var out bytes.Buffer
	cmd := exec.Command("netstat", "-ano")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: sessionCreateNoWindow}
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return parseNetstatListeners(out.String(), ports), nil
}

// processImageForPID 读 PID 的完整镜像路径（只读句柄，不要求终止权限）。
func processImageForPID(pid uint32) (string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	return stopImagePath(handle)
}
