package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGatewayBootProgressDoesNotFillFromLogVolume(t *testing.T) {
	data := "PVF memory stage=source-open elapsed=26s\n" +
		"PVF derived item cache miss key=sample\n" +
		"PVF joint item catalogs prepared in 16s\n" +
		"PVF memory stage=base-rules elapsed=44s\n" +
		"PVF memory stage=equipment-rules elapsed=45s\n" +
		"PVF memory stage=item-commerce elapsed=51s\n" +
		"PVF equipment selection prepared: rows=3174\n"
	label, pct, steps, ok := parseGatewayBootProgress(data)
	if !ok || pct != 67 || label != "装备遴选已就绪" {
		t.Fatalf("装载中期不应提前用完进度：%q %d %d %v", label, pct, steps, ok)
	}
	noise := strings.Repeat("PVF projection cache hit domain=loot\n"+
		"PVF unknown prepared: rows=99\n"+
		"PVF equipment selection prepared: rows=3174\n", 500)
	label2, pct2, steps2, _ := parseGatewayBootProgress(data + noise)
	if pct2 != pct || steps2 != steps || label2 != label {
		t.Fatalf("重复行/非步骤缓存不得推进：%q %d %d", label2, pct2, steps2)
	}
}

func TestGatewayBootProgressIncludesLateDomains(t *testing.T) {
	data := "PVF memory stage=item-commerce elapsed=51s\n"
	cases := []struct {
		line string
		pct  int
	}{
		{"PVF equipment selection prepared: rows=3174", 67},
		{"PVF full dungeons prepared: dungeons=300", 71},
		{"PVF memory stage=scenes elapsed=70s", 73},
		{"PVF season rules prepared: levels=100", 76},
		{"PVF roster backgrounds prepared: tickets=7", 78},
		{"PVF item shops prepared: shops=20", 84},
		{"PVF lotteries discovered: candidates=2871", 87},
		{"PVF towers prepared: grief top=100", 90},
		{"PVF Odyssey growth prepared: clear=50", 92},
		{"PVF candidate catalogs prepared in 110s", 93},
		{"PVF memory stage=import-collected elapsed=0s", 93},
	}
	for _, c := range cases {
		data += c.line + "\n"
		label, pct, _, ok := parseGatewayBootProgress(data)
		if !ok || pct != c.pct || label == "" || pct >= pctServer {
			t.Fatalf("%s -> %q %d %v; want %d且保留端口就绪进度", c.line, label, pct, ok, c.pct)
		}
	}
}

func TestGatewayBootProgressCachePathsAndPartialLine(t *testing.T) {
	cold := "PVF memory stage=source-open elapsed=26s\n" +
		"PVF derived item cache miss key=cold\n" +
		"PVF joint item catalogs prepared in 16s\n" +
		"PVF projection cache stored domain=ordinary-equipment\n"
	hot := strings.ReplaceAll(strings.ReplaceAll(cold, "cache miss", "cache hit"), "cache stored", "cache hit")
	_, a, sa, _ := parseGatewayBootProgress(cold)
	_, b, sb, _ := parseGatewayBootProgress(hot)
	if a != b || sa != sb {
		t.Fatalf("冷热启动应到同一步：%d/%d %d/%d", a, sa, b, sb)
	}
	_, pct, steps, _ := parseGatewayBootProgress(hot + "PVF candidate catalogs prepared in")
	if pct != b || steps != sb {
		t.Fatal("未写完的日志不得提前完成")
	}
	_, pct, steps, ok := parseGatewayBootProgress("PVF archive metadata cache miss key=x\n")
	if !ok || pct != pctStore || steps != 0 {
		t.Fatal("缓存未命中只说明正在做，不能记完成")
	}
	_, _, _, ok = parseGatewayBootProgress("PVF memory stage=scenes-extra elapsed=1s\n")
	if ok {
		t.Fatal("阶段名必须完整匹配")
	}
}

func TestGatewayBootProgressIgnoresStaleSessionLog(t *testing.T) {
	p := paths{serverDir: t.TempDir()}
	dir := filepath.Join(p.serverDir, "server", "work", "dfo-lan", "runtime", "roles_test")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "gateway.err")
	if err := os.WriteFile(path, []byte("PVF candidate catalogs prepared in 110s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	past := started.Add(-time.Minute)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := gatewayBootMark(p, started); ok {
		t.Fatal("不能把上轮已完成的日志当本轮进度")
	}
	if err := os.WriteFile(path, []byte("PVF memory stage=source-open elapsed=3s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, pct, _, ok := gatewayBootMark(p, started); !ok || pct != 33 {
		t.Fatalf("本轮日志未接入：%d %v", pct, ok)
	}
}

func TestClientLogMark(t *testing.T) {
	root := t.TempDir()
	tag := "roles_test_session"
	dir := filepath.Join(root, tag)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	waitStart := time.Now()
	p := paths{serverDir: filepath.Join(root, "x")}
	// newestSessionDirectory 只看 runtime/ 下的 roles_* 目录；构造该布局。
	rt := filepath.Join(root, "x", "server", "work", "dfo-lan", "runtime")
	if err := os.MkdirAll(filepath.Join(rt, tag), 0o755); err != nil {
		t.Fatal(err)
	}
	// 旧于本轮等待的文件不算数：mtime 拨回一分钟前。
	past := waitStart.Add(-time.Minute)
	stale := filepath.Join(rt, tag, "client.log")
	if err := os.WriteFile(stale, []byte("15 ROOT_PID 4242\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(stale, past, past); err != nil {
		t.Fatal(err)
	}
	if _, pid := clientLogMark(p, waitStart); pid != 0 {
		t.Fatalf("陈旧 client.log 不应被采信，pid=%d", pid)
	}
	fresh := "15 WFP_NOT_AVAILABLE_RUNNING_WITHOUT_ISOLATION reason=x\n" +
		"46 SYNTHETIC_TEST_ARGUMENTS 3?127.0.0.1?7001\n" +
		"46 ROOT_PID 23852\n"
	if err := os.WriteFile(stale, []byte(fresh), 0o644); err != nil {
		t.Fatal(err)
	}
	label, pid := clientLogMark(p, waitStart)
	if pid != 23852 {
		t.Fatalf("ROOT_PID 未解析：pid=%d", pid)
	}
	if !strings.Contains(label, "进程已创建") {
		t.Fatalf("最近标记应为客户端进程创建，得到 %q", label)
	}
}
