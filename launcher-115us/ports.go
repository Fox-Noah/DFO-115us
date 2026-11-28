package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// netstat without -p tcp includes both IPv4 and IPv6 TCP listeners. UDP and
// established connections are not conflicts with the launcher's TCP services.
func parsePortListeners(output string, ports []int) map[uint32][]int {
	wanted := make(map[int]bool, len(ports))
	for _, port := range ports {
		wanted[port] = true
	}
	owners := make(map[uint32][]int)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 5 || fields[0] != "TCP" || !strings.EqualFold(fields[3], "LISTENING") {
			continue
		}
		colon := strings.LastIndexByte(fields[1], ':')
		if colon < 0 {
			continue
		}
		port, err := strconv.Atoi(fields[1][colon+1:])
		if err != nil || !wanted[port] {
			continue
		}
		pid, err := strconv.ParseUint(fields[4], 10, 32)
		if err != nil || pid == 0 {
			continue
		}
		already := false
		for _, previous := range owners[uint32(pid)] {
			already = already || previous == port
		}
		if !already {
			owners[uint32(pid)] = append(owners[uint32(pid)], port)
		}
	}
	return owners
}

func portListeners(ports []int) (map[uint32][]int, error) {
	output, err := captureCommand("netstat", "-ano")
	if err != nil {
		return nil, fmt.Errorf("无法核对监听端口: %w", err)
	}
	return parsePortListeners(output, ports), nil
}

// Holding the process handle pins the process object, so forced termination
// never reopens a PID that could have been recycled since enumeration.
func stopPortListener(pid uint32, ports []int, rules []killRule, lg *logger) error {
	if pid <= 4 || pid == uint32(os.Getpid()) {
		return fmt.Errorf("端口 %s 的占用者 PID %d 不能由启动器结束", portList(ports), pid)
	}
	handle, _, callErr := procOpenProcess.Call(processQueryLimitedInfo|processTerminate|synchronize, 0, uintptr(pid))
	if handle == 0 {
		owners, err := portListeners(ports)
		if err == nil && len(owners[pid]) == 0 {
			return nil // Exited while the listener table was being inspected.
		}
		return fmt.Errorf("无法打开端口 %s 的占用者 PID %d: %v", portList(ports), pid, callErr)
	}
	defer procCloseHandle.Call(handle)
	image, err := imagePathFromHandle(handle)
	if err != nil {
		return fmt.Errorf("无法核对端口 %s 的占用者 PID %d 的镜像: %w", portList(ports), pid, err)
	}
	if !listenerOwned(image, rules) {
		return fmt.Errorf("端口 %s 被包外进程占用：PID %d (%s)；请处理该占用后再启动", portList(ports), pid, image)
	}
	var created, exited, kernel, user syscall.Filetime
	getTimes := kernel32.NewProc("GetProcessTimes")
	if ok, _, e := getTimes.Call(handle, uintptr(unsafe.Pointer(&created)), uintptr(unsafe.Pointer(&exited)),
		uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); ok == 0 {
		return fmt.Errorf("无法核对 PID %d 的进程身份: %v", pid, e)
	}
	owners, err := portListeners(ports)
	if err != nil {
		return err
	}
	if len(owners[pid]) == 0 || processHandleExited(handle) {
		return nil
	}
	lg.line("clean: port conflict ports=%s PID=%d image=%s created=%d; requesting graceful stop",
		portList(owners[pid]), pid, image, created.Nanoseconds())
	// /PID only: no image-name sweep, no child-tree termination. Try the normal
	// shutdown request before forcing the exact process object held above.
	cmd := exec.Command("taskkill", "/PID", strconv.FormatUint(uint64(pid), 10))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	graceErr := cmd.Run()
	if result, _, _ := procWaitForSingleObject.Call(handle, terminateGrace); result == 0 {
		lg.line("clean: port conflict PID=%d stopped gracefully", pid)
		return nil
	}
	// It may have released the socket without exiting; only force it while it
	// still owns a required port. Check again immediately before termination.
	owners, err = portListeners(ports)
	if err != nil {
		return err
	}
	if len(owners[pid]) == 0 || processHandleExited(handle) {
		return nil
	}
	lg.line("clean: port conflict PID=%d image=%s still listening; forcing pinned process (graceful=%v)", pid, image, graceErr)
	if ok, _, e := procTerminateProcess.Call(handle, 1); ok == 0 && !processHandleExited(handle) {
		return fmt.Errorf("端口 %s 的占用者 PID %d (%s) 无法结束: %v", portList(owners[pid]), pid, image, e)
	}
	if result, _, _ := procWaitForSingleObject.Call(handle, terminateGrace); result != 0 {
		return fmt.Errorf("端口 %s 的占用者 PID %d (%s) 未退出", portList(owners[pid]), pid, image)
	}
	lg.line("clean: port conflict PID=%d stopped; image=%s", pid, image)
	return nil
}

func processHandleExited(handle uintptr) bool {
	result, _, _ := procWaitForSingleObject.Call(handle, 0)
	return result == 0
}

func listenerOwned(image string, rules []killRule) bool {
	proc := liveProcess{name: filepath.Base(image), path: image}
	for _, rule := range rules {
		if rule.matches(proc) {
			return true
		}
	}
	return false
}

// Startup port reclamation and ordinary shutdown use the same package scope.
// 不设总时限：每轮对每个占用者做确定性的处置——本包进程会被结束，包外进程
// 与无法结束的进程由 stopPortListener 当场报错，只有释放完成才继续。
func reclaimRequiredPorts(ports []int, rules []killRule, lg *logger) error {
	for {
		owners, err := portListeners(ports)
		if err != nil {
			return err
		}
		if len(owners) == 0 {
			lg.line("clean: required TCP ports released (%s)", portList(ports))
			return nil
		}
		pids := make([]uint32, 0, len(owners))
		for pid := range owners {
			pids = append(pids, pid)
		}
		sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
		for _, pid := range pids {
			if err := stopPortListener(pid, owners[pid], rules, lg); err != nil {
				return err
			}
		}
		time.Sleep(pollInterval)
	}
}

// A socket opened by another package is never the new service's readiness.
func ownedPortReachable(port int, rules []killRule) bool {
	if !reachable(fmt.Sprintf("127.0.0.1:%d", port)) {
		return false
	}
	owners, err := portListeners([]int{port})
	if err != nil || len(owners) == 0 {
		return false
	}
	for pid := range owners {
		image, err := processImagePath(pid)
		if err != nil {
			return false
		}
		proc := liveProcess{pid: pid, name: filepath.Base(image), path: image}
		matched := false
		for _, rule := range rules {
			matched = matched || rule.matches(proc)
		}
		if !matched {
			return false
		}
	}
	return true
}
