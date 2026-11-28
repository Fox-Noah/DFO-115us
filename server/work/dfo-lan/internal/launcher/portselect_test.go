package launcher

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// ResolveGatewayPort：DFO_GATEWAY_PORT 显式值直接采用（父启动器已做过避让）。
func TestResolveGatewayPortEnvironmentOverride(t *testing.T) {
	t.Setenv("DFO_GATEWAY_PORT", "7007")
	port, source, err := ResolveGatewayPort(t.TempDir())
	if err != nil || port != 7007 || source != "environment" {
		t.Fatalf("port=%d source=%q err=%v", port, source, err)
	}
}

// 非法环境值必须报错（宁可拦下，也不要悄悄退到别的端口）。
func TestResolveGatewayPortInvalidEnvironment(t *testing.T) {
	t.Setenv("DFO_GATEWAY_PORT", "nope")
	if _, _, err := ResolveGatewayPort(t.TempDir()); err == nil {
		t.Fatal("非法 DFO_GATEWAY_PORT 应当报错")
	}
}

// 基准端口空闲时直接使用配置基准（launcher.local.json 的 gateway_port）。
func TestResolveGatewayPortUsesConfiguredBase(t *testing.T) {
	t.Setenv("DFO_GATEWAY_PORT", "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	base := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close() // 让基准空闲
	if err := os.WriteFile(filepath.Join(root, "server", "launcher.local.json"),
		[]byte(fmt.Sprintf(`{"gateway_port": %d}`, base)), 0o644); err != nil {
		t.Fatal(err)
	}
	port, _, err := ResolveGatewayPort(root)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if port != base {
		t.Fatalf("期望基准 %d，得到 %d", base, port)
	}
}

// 基准被监听时向后避让，且绝不返回仍在被监听的口（业主 2026-10-14：多版本共存）。
func TestResolveGatewayPortAvoidsBusyBase(t *testing.T) {
	t.Setenv("DFO_GATEWAY_PORT", "")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer probe.Close()
	base := probe.Addr().(*net.TCPAddr).Port
	if base >= 65535-GatewayPortScanLimit {
		t.Skip("ephemeral port too high for scan window")
	}
	if err := os.WriteFile(filepath.Join(root, "server", "launcher.local.json"),
		[]byte(fmt.Sprintf(`{"gateway_port": %d}`, base)), 0o644); err != nil {
		t.Fatal(err)
	}
	port, source, err := ResolveGatewayPort(root)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if port == base {
		t.Fatalf("基准被监听却仍选中：%d", port)
	}
	if PortListening(port, portProbeTimeout) {
		t.Fatalf("选中的端口仍在被监听：%d（%s）", port, source)
	}
}

// parseNetstatListeners：只认 LISTENING 行、端口在候选段内、PID 有效；
// 同一 PID 多端口保留、重复端口去重；ESTABLISHED 与段外端口忽略。
func TestParseNetstatListeners(t *testing.T) {
	const sample = "\n" +
		"  协议  本地地址          外部地址        状态           PID\n" +
		"  TCP    0.0.0.0:135        0.0.0.0:0       LISTENING       1084\n" +
		"  TCP    127.0.0.1:7001     0.0.0.0:0       LISTENING       9999\n" +
		"  TCP    127.0.0.1:7002     0.0.0.0:0       ESTABLISHED     9999\n" +
		"  TCP    127.0.0.1:7003     0.0.0.0:0       LISTENING       9999\n" +
		"  TCP    127.0.0.1:7003     0.0.0.0:0       LISTENING       9999\n" +
		"  TCP    [::]:7004          [::]:0          LISTENING       8888\n" +
		"  TCP    127.0.0.1:7050     0.0.0.0:0       LISTENING       notanumber\n"
	owners := parseNetstatListeners(sample, []int{7001, 7003, 7004})
	if len(owners) != 2 {
		t.Fatalf("期望 2 个 PID，得到 %v", owners)
	}
	if got := owners[9999]; len(got) != 2 || got[0] != 7001 || got[1] != 7003 {
		t.Fatalf("pid 9999 → %v，期望 [7001 7003]", got)
	}
	if got := owners[8888]; len(got) != 1 || got[0] != 7004 {
		t.Fatalf("pid 8888 → %v，期望 [7004]", got)
	}
}

// imageOwnedByGateway：目录必须在 binDir 之下（含子目录）且名为 wireprobe*.exe；
// 名字相近/前缀相近的包外镜像一律不算。
func TestImageOwnedByGateway(t *testing.T) {
	bin := filepath.Join("D:", "pkg", "server", "work", "dfo-lan", "bin")
	cases := []struct {
		image string
		want  bool
	}{
		{filepath.Join(bin, "wireprobe-pvf.exe"), true},
		{filepath.Join(bin, "wireprobe-x-20261014.exe"), true},
		{filepath.Join(bin, "sub", "wireprobe-x.exe"), true},
		{filepath.Join("D:", "pkg", "server", "work", "dfo-lan", "bin2", "wireprobe-x.exe"), false},
		{filepath.Join(bin, "DNF90Server.exe"), false},
		{filepath.Join(bin, "probe.exe"), false},
		{filepath.Join(bin, "wireprobe-x.txt"), false},
		{filepath.Join("D:", "other", "wireprobe-x.exe"), false},
	}
	for _, tc := range cases {
		if got := imageOwnedByGateway(bin, tc.image); got != tc.want {
			t.Errorf("imageOwnedByGateway(%q) = %v，期望 %v", tc.image, got, tc.want)
		}
	}
}
