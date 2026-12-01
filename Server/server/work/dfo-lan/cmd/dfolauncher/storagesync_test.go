package main

// storagesync_test.go：storage-sync 里**不碰数据库**的那一半 —— 拒绝条件（管理租约）、
// 档位解析、引擎判定。真正的数据搬运由 internal/database 的测试与实机验收覆盖。
//
// 跨引擎复制（--copy-to / --restore-to）随 PostgreSQL 一起移除（2026-10-05 业主口径，
// 见根 AGENTS.md §0.6），所以这里只剩单档的解析与拒绝断言。

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"dfolan/internal/database"
)

const testSQLiteHeader = "SQLite format 3\x00"

func writeStorageFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// storageRootWithSQLite 造一个最小包根：只有 SQLite 档的模板与一个（占位的）库文件。
func storageRootWithSQLite(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	storage := storageSyncDir(root)
	dbPath := filepath.Join(storage, "dfolan.sqlite3")
	if err := os.MkdirAll(storage, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, []byte(testSQLiteHeader), 0o644); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{"driver": "sqlite", "sqlite_path": dbPath})
	if err != nil {
		t.Fatal(err)
	}
	writeStorageFile(t, filepath.Join(storage, "local.sqlite.json"), string(body))
	return root, dbPath
}

// TestStorageSyncBlockedByAdminLease：SQLite 管理租约还在（持有者是我们这个活着的进程）时
// 必须拒绝动手 —— 这是"绝不拷一个正在写的库"的第一层；第二层是网关端口段（基准+32）。
func TestStorageSyncBlockedByAdminLease(t *testing.T) {
	root, dbPath := storageRootWithSQLite(t)
	lease := dbPath + ".admin-guard"
	if err := os.WriteFile(lease, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	store, active, err := resolveStorageSyncStore(root)
	if err != nil {
		t.Fatalf("解析档位失败：%v", err)
	}
	if active != "" {
		t.Fatalf("没有活动档（只有模板）时 active=%q", active)
	}
	if !store.usable {
		t.Fatal("没有从 local.sqlite.json 识别出可用的 SQLite 档")
	}
	blocked := storageSyncBlocked(store, root)
	if blocked == "" {
		t.Fatal("管理租约还在时没有被拒绝")
	}
	if strings.Contains(blocked, "在监听") {
		t.Skipf("网关端口段里有会话在跑，跳过租约断言：%s", blocked)
	}
	if !strings.Contains(blocked, "租约") {
		t.Fatalf("拒绝原因不是租约：%s", blocked)
	}

	// 持有者已不存在 + 超过续租窗口 = 废弃租约：不该再挡着（否则崩溃一次就永远同步不了）。
	if err := os.WriteFile(lease, []byte("999999"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(lease, old, old); err != nil {
		t.Fatal(err)
	}
	if blocked := storageSyncBlocked(store, root); strings.Contains(blocked, "租约") {
		t.Fatalf("废弃的租约仍然挡着：%s", blocked)
	}
}

// TestStorageSyncBlockedByGatewayPort：只有【本包】网关（镜像位于
// <root>/server/work/dfo-lan/bin 之下且名为 wireprobe*.exe）监听才算"服务端在跑"；
// 包外程序占着候选端口不再误拦备份/还原（2026-10-14 端口归属口径）。
// 用例把本测试二进制复制成网关镜像来扮演监听者，两种归属各验一次。
func TestStorageSyncBlockedByGatewayPort(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("监听归属核对依赖 Windows netstat 与进程镜像读取")
	}
	root, _ := storageRootWithSQLite(t)
	store, _, err := resolveStorageSyncStore(root)
	if err != nil {
		t.Fatalf("解析档位失败：%v", err)
	}
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("探测空闲端口失败：%v", err)
	}
	base := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	if base >= 65535-32 {
		t.Skip("临时端口过高，跳过")
	}
	t.Setenv("DFO_GATEWAY_PORT", strconv.Itoa(base))

	// 1) 包外监听者（名字不是 wireprobe）占着基准口：不得拦。
	foreign := startListenerHelper(t, root, "external-server.exe", base)
	if !waitListening(base) {
		t.Fatalf("外部监听者未在 %d 上就绪", base)
	}
	if blocked := storageSyncBlocked(store, root); strings.Contains(blocked, "在监听") {
		t.Fatalf("包外监听不该拦备份：%q", blocked)
	}
	foreign.kill()
	if !waitPortFree(base) {
		t.Fatalf("外部监听者退出后端口 %d 未释放", base)
	}

	// 2) 本包网关形态（bin/wireprobe-*.exe）监听：必须拦下并报出端口。
	gateway := startListenerHelper(t, root, "wireprobe-testlisten.exe", base)
	defer gateway.kill()
	if !waitListening(base) {
		t.Fatalf("本包监听者未在 %d 上就绪", base)
	}
	blocked := storageSyncBlocked(store, root)
	if !strings.Contains(blocked, "在监听") || !strings.Contains(blocked, strconv.Itoa(base)) {
		t.Fatalf("本包网关监听时必须拦下并报端口：%q", blocked)
	}
}

// listenerHelper 是扮演监听者的子进程句柄。
type listenerHelper struct{ cmd *exec.Cmd }

func (h listenerHelper) kill() {
	if h.cmd != nil && h.cmd.Process != nil {
		_ = h.cmd.Process.Kill()
		_, _ = h.cmd.Process.Wait()
	}
}

// TestGatewayListenHelper 是子进程形态：被 startListenerHelper 重新执行后绑定
// 指定端口并持续 accept，直到被杀。普通测试运行（无环境变量）直接跳过。
func TestGatewayListenHelper(t *testing.T) {
	addr := os.Getenv("DFO_TEST_GATEWAY_LISTEN")
	if addr == "" {
		t.Skip("helper 模式：仅由 startListenerHelper 拉起时运行")
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		os.Exit(3)
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			os.Exit(0)
		}
		_ = conn.Close()
	}
}

// startListenerHelper 把本测试二进制复制到 <root>/server/work/dfo-lan/bin/<exeName>
// 并以指定端口拉起：镜像位置与名字通过后，netstat 看到的监听者就带着本包归属。
func startListenerHelper(t *testing.T, root, exeName string, port int) listenerHelper {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("定位测试二进制失败：%v", err)
	}
	binDir := filepath.Join(root, "server", "work", "dfo-lan", "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(binDir, exeName)
	body, err := os.ReadFile(self)
	if err != nil {
		t.Fatalf("读测试二进制失败：%v", err)
	}
	if err := os.WriteFile(dst, body, 0o755); err != nil {
		t.Fatalf("复制测试二进制失败：%v", err)
	}
	cmd := exec.Command(dst, "-test.run", "^TestGatewayListenHelper$")
	cmd.Env = append(os.Environ(), "DFO_TEST_GATEWAY_LISTEN=127.0.0.1:"+strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Fatalf("拉起监听 helper 失败：%v", err)
	}
	h := listenerHelper{cmd: cmd}
	t.Cleanup(h.kill)
	return h
}

func waitListening(port int) bool {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

func waitPortFree(port int) bool {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 300*time.Millisecond)
		if err != nil {
			return true
		}
		_ = conn.Close()
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// TestResolveStorageSyncStoreUsesActiveProfile：活动档优先、模板兜底；活动档里写坏
// （缺少路径）要直说，模板写坏只丢这一端。
func TestResolveStorageSyncStoreUsesActiveProfile(t *testing.T) {
	root, dbPath := storageRootWithSQLite(t)
	storage := storageSyncDir(root)
	body, err := json.Marshal(map[string]any{"driver": "sqlite", "sqlite_path": dbPath})
	if err != nil {
		t.Fatal(err)
	}
	writeStorageFile(t, filepath.Join(storage, "local.json"), string(body))
	store, active, err := resolveStorageSyncStore(root)
	if err != nil {
		t.Fatalf("解析档位失败：%v", err)
	}
	if active != database.DriverSQLite {
		t.Fatalf("active = %q，期望 sqlite", active)
	}
	if !store.usable {
		t.Fatal("活动档是可用的 SQLite 档，却没被认成可用")
	}
	if got := filepath.Base(store.origin); got != "local.json" {
		t.Fatalf("没有用活动档：origin 的 basename = %s", got)
	}

	// 活动档自己写坏了（缺少路径）就直说，不能悄悄退回模板装作没事。
	writeStorageFile(t, filepath.Join(storage, "local.json"),
		`{"driver":"sqlite","sqlite_path":""}`)
	if _, _, err := resolveStorageSyncStore(root); err == nil || !strings.Contains(err.Error(), "sqlite_path") {
		t.Fatalf("活动档里缺少 sqlite_path 没有被拒绝：%v", err)
	}

	// 坏掉的是**模板**时，只丢这一端，不能拖垮整条命令（--list 照样能列备份）。
	writeStorageFile(t, filepath.Join(storage, "local.json"),
		`{"driver":"sqlite","sqlite_path":""}`)
	writeStorageFile(t, filepath.Join(storage, "local.sqlite.json"),
		`{"driver":"sqlite","sqlite_path":""}`)
	if _, _, err := resolveStorageSyncStore(root); err == nil || !strings.Contains(err.Error(), "sqlite_path") {
		t.Fatalf("活动档坏档时必须报错，得到：%v", err)
	}

	// 活动档是 PostgreSQL 档（已不再支持）：不能当成 SQLite 去备份一个不存在的文件。
	writeStorageFile(t, filepath.Join(storage, "local.json"), `{"driver":"postgres"}`)
	store, active, err = resolveStorageSyncStore(root)
	if err != nil {
		t.Fatalf("PostgreSQL 档不该让解析报错（应当被识别为不可用）：%v", err)
	}
	if active != database.DriverPostgres {
		t.Fatalf("active = %q，期望 postgres（用于给出「该引擎已移除」的说明）", active)
	}
	if store.usable {
		t.Fatal("PostgreSQL 档被当成了可用的 SQLite 档")
	}
}

// TestProfileEngine：档位判据。空档**不能**兜底成 SQLite —— 那会让"备份当前档"去读一个
// 并不存在的文件；写了 postgres 的要原样返回，好让上层明确报"该引擎已移除"。
func TestProfileEngine(t *testing.T) {
	if got := profileEngine(map[string]any{"driver": "sqlite"}); got != database.DriverSQLite {
		t.Errorf("driver=sqlite → %q", got)
	}
	if got := profileEngine(map[string]any{"postgres_dsn": "postgres://x"}); got != database.DriverPostgres {
		t.Errorf("postgres_dsn → %q", got)
	}
	if got := profileEngine(map[string]any{"sqlite_path": "/x.sqlite3"}); got != database.DriverSQLite {
		t.Errorf("sqlite_path → %q", got)
	}
	if got := profileEngine(map[string]any{}); got != "" {
		t.Errorf("空档 → %q，期望空串", got)
	}
	if got := profileEngine(map[string]any{"driver": "MySQL"}); got != "" {
		t.Errorf("未知 driver → %q", got)
	}
}
