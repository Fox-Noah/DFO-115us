package main

import (
	"fmt"
	"path/filepath"
	"time"
	"unsafe"
)

type clientOutcome struct {
	pid  uint32
	code *uint32
}

// Open a read-only handle and validate its image using that same handle.
// Holding it through exit preserves the exit code and avoids PID reuse.
func openClientObservation(pid uint32, image string) uintptr {
	handle, _, _ := procOpenProcess.Call(processQueryLimitedInfo|synchronize, 0, uintptr(pid))
	if handle == 0 {
		return 0
	}
	path, err := imagePathFromHandle(handle)
	if err != nil || !samePath(path, image) {
		procCloseHandle.Call(handle)
		return 0
	}
	return handle
}

func observedExitCode(handle uintptr) (uint32, bool) {
	if handle == 0 {
		return 0, false
	}
	status, _, _ := procWaitForSingleObject.Call(handle, 0)
	if status != 0 {
		return 0, false
	}
	var code uint32
	ok, _, _ := procGetExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&code)))
	return code, ok != 0
}

func waitForClientExit(p paths, lg *logger, pids []uint32) []clientOutcome {
	start := time.Now()
	outcomes := make([]clientOutcome, len(pids))
	handles := make([]uintptr, len(pids))
	for i, pid := range pids {
		outcomes[i].pid = pid
		handles[i] = openClientObservation(pid, filepath.Join(p.clientDir, clientExe))
		if handles[i] == 0 {
			lg.line("client observer: cannot open owned PID %d; exit code remains unknown", pid)
		}
	}
	defer func() {
		for _, handle := range handles {
			if handle != 0 {
				procCloseHandle.Call(handle)
			}
		}
	}()
	for {
		active := false
		for i, handle := range handles {
			if handle == 0 || outcomes[i].code != nil {
				continue
			}
			if code, ok := observedExitCode(handle); ok {
				outcomes[i].code = &code
				lg.line("client exit: pid=%d code=0x%08X", outcomes[i].pid, code)
			} else {
				status, _, _ := procWaitForSingleObject.Call(handle, 0)
				active = active || status == 0x102
			}
		}
		if !active && len(clientProcesses(p.clientDir)) == 0 {
			lg.line("client exited after %s", time.Since(start).Round(time.Second))
			return outcomes
		}
		time.Sleep(time.Second)
	}
}

func clientExitText(outcomes []clientOutcome) (string, bool) {
	known := len(outcomes) > 0
	for _, outcome := range outcomes {
		if outcome.code == nil {
			known = false
			continue
		}
		if *outcome.code != 0 {
			return fmt.Sprintf("客户端异常退出（0x%08X），请查看闪退日志", *outcome.code), true
		}
	}
	if !known {
		return "客户端已退出（退出码未知）", false
	}
	return "客户端已正常退出", false
}
