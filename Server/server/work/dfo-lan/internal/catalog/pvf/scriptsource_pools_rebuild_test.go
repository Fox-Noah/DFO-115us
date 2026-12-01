package pvf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPoolSidecarAutoRebuildNative 用真实部署环境验证「sidecar 过期 → 按现役客户端 PVF 自动重建」。
//
//	DFO_SCRIPTSRC_POOL_REBUILD=1  启用；DFO_SCRIPTSRC_DIR=<script/ 目录> 指定真实源。
//
// 步骤：把 <script>/.pvf-sync/pools.bin 头部的来源 sha 改成占位值制造「过期」→ 打开 ScriptSource
// → 经巴卡尔真实 Type10 消费点触发 ResolveString → 断言非空、且 sidecar 已与 manifest 校验和一致。
// 失败时还原原始字节；成功时保留重建结果（即新鲜态）。
func TestPoolSidecarAutoRebuildNative(t *testing.T) {
	if os.Getenv("DFO_SCRIPTSRC_POOL_REBUILD") != "1" {
		t.Skip("set DFO_SCRIPTSRC_POOL_REBUILD=1 and DFO_SCRIPTSRC_DIR to exercise the native pool auto rebuild")
	}
	scriptDir := strings.TrimSpace(os.Getenv("DFO_SCRIPTSRC_DIR"))
	if scriptDir == "" {
		t.Fatal("DFO_SCRIPTSRC_DIR is required")
	}
	sidecar := filepath.Join(scriptDir, ".pvf-sync", "pools.bin")
	orig, err := os.ReadFile(sidecar)
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	stale := append([]byte(nil), orig...)
	for i := 16; i < 80; i++ { // 头部 16:80 = 来源 pvf sha256 文本（见 poolsidecar.go 布局注释）
		stale[i] = '0'
	}
	if err := os.WriteFile(sidecar, stale, 0o644); err != nil {
		t.Fatalf("stamp stale sidecar: %v", err)
	}
	rebuilt := false
	defer func() {
		if !rebuilt {
			_ = os.WriteFile(sidecar, orig, 0o644)
		}
	}()

	src, err := OpenScripts(scriptDir)
	if err != nil {
		t.Fatalf("OpenScripts: %v", err)
	}
	defer src.Close()

	// 与 catalog/bakal_stage.go 相同的真实消费点：proc.act 里的 Type10 池偏移。
	ts, err := src.Tokens("contents/2022/bakalraid/monster/bakal/action/proc.act")
	if err != nil {
		t.Fatalf("Tokens(proc.act): %v", err)
	}
	got := ""
	for _, tok := range ts {
		if tok.Type == 10 {
			if got = src.ResolveString(int(tok.Value)); got != "" {
				break
			}
		}
	}
	if got == "" {
		t.Fatal("ResolveString 仍为空：自动重建未生效")
	}
	sha, _, err := LoadPoolSidecar(sidecar)
	if err != nil {
		t.Fatalf("reload sidecar: %v", err)
	}
	if src.index == nil || !src.index.headerChecksum || !strings.EqualFold(sha, src.index.checksum) {
		t.Fatalf("sidecar sha=%q 与 manifest 校验和不一致（headerChecksum=%v）", sha, src.index != nil && src.index.headerChecksum)
	}
	rebuilt = true
	t.Logf("自动重建成功：sidecar sha=%s；首个 Type10 解析=%q", sha, got)
}
