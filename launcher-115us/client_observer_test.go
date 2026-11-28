package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// This is a copy of the Go test executable in a temporary directory. It never
// loads game files and exits only after the parent releases its stdin.
func TestClientObserverHelper(t *testing.T) {
	text := os.Getenv("DNF_CLIENT_OBSERVER_TEST_EXIT")
	if text == "" {
		return
	}
	code, err := strconv.ParseUint(text, 0, 32)
	if err != nil {
		os.Exit(2)
	}
	fmt.Println("ready")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(int(code))
}

func TestObserveOwnedProcessExitWithoutTermination(t *testing.T) {
	for _, code := range []uint32{0, 0xc0000005} {
		t.Run(fmt.Sprintf("0x%08X", code), func(t *testing.T) {
			dir := t.TempDir()
			image := filepath.Join(dir, "client-fixture.exe")
			raw, err := os.ReadFile(os.Args[0])
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(image, raw, 0700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(image, "-test.run=^TestClientObserverHelper$")
			cmd.Env = append(os.Environ(), fmt.Sprintf("DNF_CLIENT_OBSERVER_TEST_EXIT=0x%08X", code))
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { in.Close(); _ = cmd.Wait() }()
			scan := bufio.NewScanner(out)
			if !scan.Scan() || scan.Text() != "ready" {
				t.Fatal("fixture did not start")
			}
			pid := uint32(cmd.Process.Pid)
			if h := openClientObservation(pid, filepath.Join(dir, "foreign.exe")); h != 0 {
				procCloseHandle.Call(h)
				t.Fatal("accepted a different image path")
			}
			h := openClientObservation(pid, image)
			if h == 0 {
				t.Fatal("cannot observe owned fixture")
			}
			defer procCloseHandle.Call(h)
			if _, ok := observedExitCode(h); ok {
				t.Fatal("invented an exit for the running fixture")
			}
			if _, err := fmt.Fprintln(in, "release"); err != nil {
				t.Fatal(err)
			}
			_ = cmd.Wait()
			got, ok := observedExitCode(h)
			if !ok || got != code {
				t.Fatalf("exit code got 0x%08X known=%v, want 0x%08X", got, ok, code)
			}
		})
	}
}
