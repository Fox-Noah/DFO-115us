//go:build !windows

package launcher

// sessionport_other.go —— 非 Windows 平台没有 netstat -ano 与进程镜像接口：
// 返回错误让调用方走"保守"分支（不可核对时不误报"已停止"）。

import "errors"

func netstatListenerOwners(ports []int) (map[uint32][]int, error) {
	return nil, errors.New("listener inspection is only implemented on Windows")
}

func processImageForPID(pid uint32) (string, error) {
	return "", errors.New("process image inspection is only implemented on Windows")
}
