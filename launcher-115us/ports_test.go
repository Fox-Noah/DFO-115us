package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
)

func TestParsePortListeners(t *testing.T) {
	output := `
 TCP 0.0.0.0:7001 0.0.0.0:0 LISTENING 101
 TCP [::]:7001 [::]:0 LISTENING 101
 TCP [::1]:25438 [::]:0 LISTENING 202
 TCP 127.0.0.1:26388 0.0.0.0:0 LISTENING 101
 TCP 127.0.0.1:17001 0.0.0.0:0 LISTENING 303
 TCP 127.0.0.1:7001 127.0.0.1:40 ESTABLISHED 404
 UDP [::]:7001 *:* 505
 TCP [::]:7001 [::]:0 LISTENING bogus
`
	want := map[uint32][]int{101: {7001, 26388}, 202: {25438}}
	if got := parsePortListeners(output, []int{7001, 25438, 26388}); !reflect.DeepEqual(got, want) {
		t.Fatalf("listener identities: got %v, want %v", got, want)
	}
}

// Child process used only by this test suite. Each copy is in a different
// directory but has the same image name, modelling two DNF installations.
func TestPortListenerHelper(t *testing.T) {
	if os.Getenv("DNF_START_PORT_TEST_HELPER") != "1" {
		return
	}
	v4, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		os.Exit(90)
	}
	v6, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		os.Exit(91)
	}
	ports := []int{v4.Addr().(*net.TCPAddr).Port, v6.Addr().(*net.TCPAddr).Port}
	raw, _ := json.Marshal(ports)
	fmt.Println(string(raw))
	// Keep sockets and process alive; the parent explicitly closes only the
	// conflicting process and checks that the same-name control survives.
	for {
		conn, err := v4.Accept()
		if err != nil {
			os.Exit(92)
		}
		_ = conn.Close()
	}
}

func launchPortTestHelper(t *testing.T, dir string) (*exec.Cmd, []int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(dir, "df_channel_r.exe")
	if err := os.WriteFile(image, raw, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(image, "-test.run=^TestPortListenerHelper$")
	cmd.Env = append(os.Environ(), "DNF_START_PORT_TEST_HELPER=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	scanner := bufio.NewScanner(pipe)
	if !scanner.Scan() {
		t.Fatal("test listener did not report IPv4/IPv6 ports")
	}
	var ports []int
	if err := json.Unmarshal(scanner.Bytes(), &ports); err != nil || len(ports) != 2 {
		t.Fatalf("invalid helper readiness: %q (%v)", scanner.Text(), err)
	}
	return cmd, ports
}

func TestReclaimActualIPv4IPv6KeepsOtherInstallation(t *testing.T) {
	dir := t.TempDir()
	conflict, ports := launchPortTestHelper(t, filepath.Join(dir, "other-dnf"))
	control, controlPorts := launchPortTestHelper(t, filepath.Join(dir, "same-name-control"))
	owners, err := portListeners(ports)
	if err != nil || len(owners[uint32(conflict.Process.Pid)]) != 2 {
		t.Fatalf("both TCP families must be identified: %v (%v)", owners, err)
	}
	foreignRules := []killRule{{dir: filepath.Join(dir, "115US"), exact: []string{"df_channel_r.exe"}}}
	if ownedPortReachable(ports[0], foreignRules) {
		t.Fatal("external service was accepted as package readiness")
	}
	actualRules := []killRule{{dir: filepath.Join(dir, "other-dnf"), exact: []string{"df_channel_r.exe"}}}
	if !ownedPortReachable(ports[0], actualRules) {
		t.Fatal("actual package listener was not detected as ready")
	}
	if err := terminatePID(liveProcess{pid: uint32(control.Process.Pid), path: filepath.Join(dir, "115US", "df_channel_r.exe")}); err == nil {
		t.Fatal("changed process image was accepted for package cleanup")
	}
	lg := newLogger(filepath.Join(dir, "ports.log"), dir)
	if err := reclaimRequiredPorts(ports, foreignRules, lg); err == nil {
		t.Fatal("foreign listener was accepted for reclamation")
	}
	if remaining, err := portListeners(ports); err != nil || len(remaining[uint32(conflict.Process.Pid)]) != 2 {
		t.Fatalf("foreign process was touched: %v (%v)", remaining, err)
	}
	if err := reclaimRequiredPorts(ports, actualRules, lg); err != nil {
		t.Fatal(err)
	}
	if remaining, err := portListeners(ports); err != nil || len(remaining) != 0 {
		t.Fatalf("required ports not released: %v (%v)", remaining, err)
	}
	if remaining, err := portListeners(controlPorts); err != nil || len(remaining[uint32(control.Process.Pid)]) != 2 {
		t.Fatalf("same-name nonconflicting process was touched: %v (%v)", remaining, err)
	}
	if err := reclaimRequiredPorts(ports, actualRules, lg); err != nil {
		t.Fatalf("repeated cleanup was not idempotent: %v", err)
	}
}

func TestRefusesSelfAndSystemPortOwners(t *testing.T) {
	for _, pid := range []uint32{4, uint32(os.Getpid())} {
		if err := stopPortListener(pid, []int{7001}, nil, nil); err == nil {
			t.Fatalf("unsafe owner PID %d was accepted", pid)
		}
	}
}

func TestPortInspectionFailureDoesNotMeanFree(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := portListeners([]int{7001}); err == nil {
		t.Fatal("missing listener tool was accepted")
	}
	if !portBusy(7001) {
		t.Fatal("failed listener inspection was treated as free")
	}
	if err := reclaimRequiredPorts([]int{7001}, nil, nil); err == nil {
		t.Fatal("startup cleanup continued without a listener table")
	}
}
