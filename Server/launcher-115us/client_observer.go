package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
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
			logClientFaults(lg, start, outcomes)
			return outcomes
		}
		time.Sleep(time.Second)
	}
}

// Application Error event 1000 identifies the faulting process by PID.
// Query the local machine so a LAN guest records its own crashes.
func logClientFaults(lg *logger, started time.Time, outcomes []clientOutcome) {
	time.Sleep(1500 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	query := fmt.Sprintf("*[System[Provider[@Name='Application Error'] and EventID=1000 and TimeCreated[@SystemTime >= '%s']]]", started.UTC().Format(time.RFC3339Nano))
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "wevtutil.exe"), "qe", "Application", "/q:"+query, "/f:xml", "/e:Events", "/rd:true")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	raw, err := cmd.Output()
	if err != nil {
		lg.line("client fault event lookup failed: %v", err)
		return
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return
	}
	var report struct {
		Events []struct {
			Data []struct {
				Name  string `xml:"Name,attr"`
				Value string `xml:",chardata"`
			} `xml:"EventData>Data"`
		} `xml:"Event"`
	}
	if err := xml.Unmarshal(raw, &report); err != nil {
		lg.line("client fault event decode failed: %v", err)
		return
	}
	for _, event := range report.Events {
		fields := make(map[string]string, len(event.Data))
		for _, entry := range event.Data {
			fields[entry.Name] = entry.Value
		}
		if !strings.EqualFold(fields["AppName"], clientExe) {
			continue
		}
		pid, err := strconv.ParseUint(fields["ProcessId"], 0, 32)
		if err != nil {
			continue
		}
		for _, outcome := range outcomes {
			if uint64(outcome.pid) == pid {
				lg.line("client fault: pid=%d module=%q exception=%q offset=%q report=%q", pid, fields["ModuleName"], fields["ExceptionCode"], fields["FaultingOffset"], fields["IntegratorReportId"])
				break
			}
		}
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
