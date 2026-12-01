package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

type lifetimeState struct {
	PID     int
	Child   int
	Address string
}

func lifetimeHelperCommand(role, dir, mode string, owner int) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestSessionLifetimeHelper$")
	cmd.Env = append(os.Environ(), "DFO_LIFETIME_ROLE="+role, "DFO_LIFETIME_DIR="+dir,
		"DFO_LIFETIME_MODE="+mode, "DFO_LIFETIME_OWNER="+strconv.Itoa(owner))
	hideConsoleWindow(cmd)
	return cmd
}

func lifetimeWrite(t *testing.T, path string, value lifetimeState) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func lifetimeRead(t *testing.T, path string) lifetimeState {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		var state lifetimeState
		if err == nil && json.Unmarshal(data, &state) == nil {
			return state
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("helper did not become ready: %s", path)
	return lifetimeState{}
}

func lifetimeAwaitRequest(path string) {
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Helpers are test executables with loopback listeners, never DFO.exe or a real
// gateway. The native helper uses the exact job and child-wait implementations.
func TestSessionLifetimeHelper(t *testing.T) {
	role := os.Getenv("DFO_LIFETIME_ROLE")
	if role == "" {
		return
	}
	dir, mode := os.Getenv("DFO_LIFETIME_DIR"), os.Getenv("DFO_LIFETIME_MODE")
	switch role {
	case "leaf":
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		lifetimeWrite(t, filepath.Join(dir, "leaf.json"), lifetimeState{PID: os.Getpid(), Address: listener.Addr().String()})
		lifetimeAwaitRequest(filepath.Join(dir, "leaf.exit"))
	case "owner", "bridge":
		owner := os.Getpid()
		if role == "bridge" {
			owner, _ = strconv.Atoi(os.Getenv("DFO_LIFETIME_OWNER"))
		}
		cmd := lifetimeHelperCommand("native", dir, mode, owner)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		lifetimeAwaitRequest(filepath.Join(dir, role+".exit"))
		os.Exit(0) // Deliberately do not wait/kill children: ownership must do it.
	case "native":
		owner, err := strconv.Atoi(os.Getenv("DFO_LIFETIME_OWNER"))
		if err != nil {
			t.Fatal(err)
		}
		if err := GuardSessionLifetime(owner); err != nil {
			t.Fatal(err)
		}
		child, err := startChild(lifetimeHelperCommand("leaf", dir, mode, 0))
		if err != nil {
			t.Fatal(err)
		}
		leaf := lifetimeRead(t, filepath.Join(dir, "leaf.json"))
		lifetimeWrite(t, filepath.Join(dir, "native.json"), lifetimeState{PID: os.Getpid(), Child: leaf.PID, Address: leaf.Address})
		lifetimeAwaitRequest(filepath.Join(dir, "native.exit"))
		switch mode {
		case "interrupt":
			signals := make(chan os.Signal, 1)
			signals <- os.Interrupt
			if err := waitForServerExit(context.Background(), child, signals); err != nil {
				t.Fatal(err)
			}
			if !child.exited() {
				t.Fatal("interrupt returned with a live child")
			}
		case "cancel":
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if err := waitForServerExit(ctx, child, nil); err != context.Canceled || !child.exited() {
				t.Fatalf("cancel did not reap child: %v", err)
			}
		}
		os.Exit(0) // No defer: test kernel job cleanup on ordinary process exit too.
	default:
		t.Fatalf("unknown helper role %q", role)
	}
}

func lifetimeStart(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("helper did not exit during cleanup")
		}
	})
}

func lifetimeProcess(t *testing.T, pid int) windows.Handle {
	t.Helper()
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = windows.CloseHandle(handle) })
	return handle
}

func TestSessionLifetimeCleanup(t *testing.T) {
	controlDir := t.TempDir()
	control := lifetimeHelperCommand("leaf", controlDir, "", 0)
	lifetimeStart(t, control)
	controlState := lifetimeRead(t, filepath.Join(controlDir, "leaf.json"))
	controlHandle := lifetimeProcess(t, controlState.PID)
	for _, mode := range []string{"exit", "kill-native", "owner-exit", "kill-owner", "bridge-exit", "interrupt", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			role := "native"
			if mode == "owner-exit" || mode == "kill-owner" {
				role = "owner"
			} else if mode == "bridge-exit" {
				role = "bridge"
			}
			cmd := lifetimeHelperCommand(role, dir, mode, os.Getpid())
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			lifetimeStart(t, cmd)
			state := lifetimeRead(t, filepath.Join(dir, "native.json"))
			native := lifetimeProcess(t, state.PID)
			leaf := lifetimeProcess(t, state.Child)
			switch mode {
			case "bridge-exit":
				bridge := lifetimeProcess(t, cmd.Process.Pid)
				if err := os.WriteFile(filepath.Join(dir, "bridge.exit"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
				if status, err := windows.WaitForSingleObject(bridge, 5000); err != nil || status != windows.WAIT_OBJECT_0 {
					t.Fatalf("short-lived helper did not exit: wait=%d err=%v", status, err)
				}
				if status, _ := windows.WaitForSingleObject(native, 0); status != uint32(windows.WAIT_TIMEOUT) {
					t.Fatal("session followed short-lived helper instead of persistent owner")
				}
				if err := os.WriteFile(filepath.Join(dir, "native.exit"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			case "kill-native", "kill-owner":
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			default:
				request := "native.exit"
				if mode == "owner-exit" {
					request = "owner.exit"
				}
				if err := os.WriteFile(filepath.Join(dir, request), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, process := range []windows.Handle{native, leaf} {
				status, err := windows.WaitForSingleObject(process, 5000)
				if err != nil || status != windows.WAIT_OBJECT_0 {
					t.Fatalf("session process survived %s: wait=%d err=%v", mode, status, err)
				}
			}
			listener, err := net.Listen("tcp4", state.Address)
			if err != nil {
				t.Fatalf("port was not released after %s: %v", mode, err)
			}
			_ = listener.Close()
			if status, _ := windows.WaitForSingleObject(controlHandle, 0); status != uint32(windows.WAIT_TIMEOUT) {
				t.Fatal("unrelated same-image control process was stopped")
			}
			conn, err := net.DialTimeout("tcp4", controlState.Address, time.Second)
			if err != nil {
				t.Fatal("control listener was affected: ", err)
			}
			_ = conn.Close()
		})
	}
}

func TestSessionLifetimeRejectsInvalidOwner(t *testing.T) {
	for _, pid := range []int{-1, 0, os.Getpid(), int(^uint32(0))} {
		if err := GuardSessionLifetime(pid); err == nil {
			t.Fatalf("accepted invalid owner %d", pid)
		}
	}
	dir := t.TempDir()
	cmd := lifetimeHelperCommand("leaf", dir, "", 0)
	lifetimeStart(t, cmd)
	state := lifetimeRead(t, filepath.Join(dir, "leaf.json"))
	if err := GuardSessionLifetime(state.PID); err == nil {
		t.Fatal(fmt.Sprintf("accepted a newer process as owner: %d", state.PID))
	}
}
