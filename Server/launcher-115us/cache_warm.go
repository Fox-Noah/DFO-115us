package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"syscall"
)

const warmMarkerFile = ".catalog-warm-input"

type derivedWarmup struct {
	cmd  *exec.Cmd
	done chan struct{}
}

// This marker only avoids repeating the optional work on opening the window.
// The gateway still identifies and loads its actual PVF caches independently.
func warmFingerprint(p paths, cfg config) string {
	h := sha256.New()
	pick := func(path string) {
		st, err := os.Stat(path)
		if err != nil {
			fmt.Fprintf(h, "missing:%s;", filepath.Base(path))
			return
		}
		fmt.Fprintf(h, "%s:%d:%d;", filepath.Base(path), st.Size(), st.ModTime().UnixNano())
	}
	binary := ""
	if cfg.serverBinary != "" {
		binary = absFrom(filepath.Join(p.serverDir, "server"), cfg.serverBinary)
	}
	if binary == "" {
		binary = filepath.Join(p.serverBinDir, "wireprobe-pvf.exe")
	}
	pick(binary)
	pick(filepath.Join(p.clientDir, clientPvf))
	// 策略 JSON 参与派生键；按名字排序取其 size+mtime。
	configs := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "configs")
	if ents, err := os.ReadDir(configs); err == nil {
		names := make([]string, 0, len(ents))
		for _, e := range ents {
			if filepath.Ext(e.Name()) == ".json" {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			pick(filepath.Join(configs, n))
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func warmStateDir(p paths) string {
	return filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime", "pvf-cache")
}

func recordWarmInputs(dir, fingerprint string, lg *logger) {
	if err := os.WriteFile(filepath.Join(dir, warmMarkerFile), []byte(fingerprint), 0o644); err != nil {
		lg.line("derived warm: could not write input marker: %v", err)
	}
}

func (a *app) prefetchDerivedCache() {
	p, cfg, lg := a.p, a.cfg, a.lg
	launcher := filepath.Join(p.serverBinDir, "dfolauncher.exe")
	if !regularFile(launcher) || serverReady(p, cfg) {
		return
	}
	stateDir := warmStateDir(p)
	fp := warmFingerprint(p, cfg)
	marker := filepath.Join(stateDir, warmMarkerFile)
	if data, err := os.ReadFile(marker); err == nil && string(data) == fp {
		return
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return
	}
	cmd := exec.Command(launcher, "launch", "--prepare-only", "--root", p.serverDir, "--owner-pid", strconv.Itoa(os.Getpid()))
	cmd.Dir = p.serverDir
	// 低优先级 + 无窗口：预热不能跟正式启动争资源。
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow | 0x00004000}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	a.mu.Lock()
	if a.opSerial != 0 || a.closePending {
		a.mu.Unlock()
		return
	}
	scratch, err := os.MkdirTemp(stateDir, ".launcher-warm-")
	if err != nil {
		a.mu.Unlock()
		lg.line("derived warm: create scratch directory: %v", err)
		return
	}
	cmd.Env = append(os.Environ(), "DFO_PVF_CACHE_SCRATCH="+scratch)
	if err := cmd.Start(); err != nil {
		a.mu.Unlock()
		_ = os.RemoveAll(scratch)
		lg.line("derived warm: start failed: %v", err)
		return
	}
	warm := &derivedWarmup{cmd: cmd, done: make(chan struct{})}
	a.warm = warm
	a.mu.Unlock()
	lg.line("derived warm: started prepare-only (pid %d, fp %s)", cmd.Process.Pid, fp[:12])
	err = cmd.Wait()
	if cleanupErr := os.RemoveAll(scratch); cleanupErr != nil {
		lg.line("derived warm: remove scratch directory: %v", cleanupErr)
	}
	if err != nil {
		lg.line("derived warm: prepare-only exited: %v", err)
	} else {
		recordWarmInputs(stateDir, fp, lg)
		lg.line("derived warm: prepared")
	}
	a.mu.Lock()
	a.warm = nil
	close(warm.done)
	a.mu.Unlock()
}

func (a *app) stopDerivedWarmup() {
	a.mu.Lock()
	warm := a.warm
	a.mu.Unlock()
	if warm != nil {
		// The orchestration process owns a Windows Job for its entire subtree.
		_ = warm.cmd.Process.Kill()
		<-warm.done
	}
}
