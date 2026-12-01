package pvf

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func utf16z(s string) []byte {
	b := utf16le(s)
	return append(b, 0, 0)
}

// TestPoolSidecarRoundTrip 验证 dump → decode 往返与 resolve 结果（小块走 raw）。
func TestPoolSidecarRoundTrip(t *testing.T) {
	strA := []byte("hello\x00world\x00`toint(o:getHpRate())`\x00")
	strW := utf16z("名字")

	a := &Archive{strA: strA, strW: strW}
	data, err := a.DumpPoolSidecar("")
	if err != nil {
		t.Fatalf("DumpPoolSidecar: %v", err)
	}
	sha, pools, sizeA, sizeW, err := decodePoolSidecar(data)
	if err != nil {
		t.Fatalf("decodePoolSidecar: %v", err)
	}
	if sha != "" {
		t.Fatalf("sha = %q want empty", sha)
	}
	if sizeA != len(strA) || sizeW != len(strW) {
		t.Fatalf("sizes = %d/%d want %d/%d", sizeA, sizeW, len(strA), len(strW))
	}

	// resolve 与二进制内部池一致。
	cases := map[int]string{0: "hello", 12: "world", 1: "名字"}
	for off, want := range cases {
		if got := pools.resolve(off); got != want {
			t.Errorf("resolve(%d) = %q want %q", off, got, want)
		}
	}
	// 越界/负值返回空。
	if got := pools.resolve(-1); got != "" {
		t.Errorf("resolve(-1) = %q", got)
	}
	if got := pools.resolve(1 << 20); got != "" {
		t.Errorf("resolve(oob) = %q", got)
	}

	// 头部被篡改 → 校验和失败。
	bad := append([]byte(nil), data...)
	bad[len(bad)-1] ^= 0xFF
	if _, _, _, _, err := decodePoolSidecar(bad); err == nil {
		t.Fatalf("expected checksum mismatch error")
	}
}

// TestPoolSidecarBlockCompressed 验证大池走分块压缩路径且 resolve 与原始池一致。
func TestPoolSidecarBlockCompressed(t *testing.T) {
	// 构造 > 64 KiB 的 ANSI 池，使 compressPool 走 blocks 分支。
	var strA []byte
	offsets := map[int]string{}
	for i := 0; i < 9000; i++ {
		s := "entry-" + strconvItoa(i) + "-padding\x00"
		offsets[len(strA)<<1] = strings.TrimSuffix(s, "\x00")
		strA = append(strA, s...)
	}
	if len(strA) <= stringPoolBlockSize {
		t.Fatalf("pool too small: %d", len(strA))
	}
	a := &Archive{strA: strA}
	data, err := a.DumpPoolSidecar("")
	if err != nil {
		t.Fatalf("DumpPoolSidecar: %v", err)
	}
	// 压缩后应显著小于原始（分块 zlib）。
	if len(data) >= len(strA) {
		t.Fatalf("expected compressed sidecar; got %d >= %d", len(data), len(strA))
	}
	_, pools, sizeA, _, err := decodePoolSidecar(data)
	if err != nil {
		t.Fatalf("decodePoolSidecar: %v", err)
	}
	if sizeA != len(strA) {
		t.Fatalf("sizeA = %d want %d", sizeA, len(strA))
	}
	// 抽取若干偏移（含跨块）逐一比对。
	checked := 0
	for off, want := range offsets {
		if got := pools.resolve(off); got != want {
			t.Fatalf("resolve(%d) = %q want %q", off, got, want)
		}
		checked++
		if checked >= 50 {
			break
		}
	}
	if checked == 0 {
		t.Fatalf("no offsets checked")
	}
	// 与原始字节展开一致。
	gotA, gotW, err := pools.expanded()
	if err != nil {
		t.Fatalf("expanded: %v", err)
	}
	if string(gotA) != string(strA) || len(gotW) != 0 {
		t.Fatalf("expanded mismatch (A=%d W=%d)", len(gotA), len(gotW))
	}
}

func strconvItoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	return string(b[p:])
}

// TestScriptSourceResolveViaSidecar 验证文本源经 sidecar 解析 Type10 偏移。
func TestScriptSourceResolveViaSidecar(t *testing.T) {
	strA := []byte("alpha\x00`x>y`\x00")
	strW := utf16z("宽字符")

	// 无 header 的 .partial：不做 sha 比对，直接采用 sidecar。
	dir, _ := writeMiniSource(t, false, defaultMiniEntries())
	meta := filepath.Join(dir, scriptIndexMetaDir)
	a := &Archive{strA: strA, strW: strW}
	if _, err := a.WritePoolSidecar(filepath.Join(meta, "pools.bin"), ""); err != nil {
		t.Fatalf("WritePoolSidecar: %v", err)
	}
	src, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("OpenScripts: %v", err)
	}
	defer src.Close()

	bin := &Archive{strA: strA, strW: strW}
	for _, off := range []int{0, 12, 1} {
		want := bin.resolveString(off)
		if got := src.ResolveString(off); got != want {
			t.Errorf("ResolveString(%d) = %q want %q", off, got, want)
		}
	}
}

// TestScriptSourcePoolsStaleSidecarRefused 验证 sidecar 与 manifest 头不一致时被拒用。
func TestScriptSourcePoolsStaleSidecarRefused(t *testing.T) {
	strA := []byte("alpha\x00")
	dir, pvfSha := writeMiniSource(t, true, defaultMiniEntries())
	meta := filepath.Join(dir, scriptIndexMetaDir)
	a := &Archive{strA: strA}
	// 用一个与 manifest 头不同的 sha 写 sidecar。
	other := hex.EncodeToString(make([]byte, 32))
	if _, err := a.WritePoolSidecar(filepath.Join(meta, "pools.bin"), other); err != nil {
		t.Fatalf("WritePoolSidecar: %v", err)
	}
	src, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("OpenScripts: %v", err)
	}
	defer src.Close()
	if src.Snapshot().Checksum != pvfSha {
		t.Fatalf("checksum = %q want %q", src.Snapshot().Checksum, pvfSha)
	}
	if got := src.ResolveString(0); got != "" {
		t.Fatalf("stale sidecar should be refused; got %q", got)
	}
}

// TestScriptSourceLoadPoolsInjection 验证 LoadPools 直接注入可用。
func TestScriptSourceLoadPoolsInjection(t *testing.T) {
	dir, _ := writeMiniSource(t, false, defaultMiniEntries())
	src, err := OpenScripts(dir)
	if err != nil {
		t.Fatalf("OpenScripts: %v", err)
	}
	defer src.Close()

	if got := src.ResolveString(0); got != "" {
		t.Fatalf("expected empty before injection, got %q", got)
	}
	if err := src.LoadPools([]byte("alpha\x00"), nil); err != nil {
		t.Fatalf("LoadPools: %v", err)
	}
	if got := src.ResolveString(0); got != "alpha" {
		t.Fatalf("ResolveString after injection = %q want alpha", got)
	}
	if err := src.LoadPools(nil, nil); err == nil {
		t.Fatalf("expected error for empty pools")
	}
}

// TestPoolSidecarFileFormat 确认落盘文件的 magic/版本。
func TestPoolSidecarFileFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pools.bin")
	a := &Archive{strA: []byte("x\x00")}
	n, err := a.WritePoolSidecar(path, "")
	if err != nil || n <= poolSidecarHeader {
		t.Fatalf("WritePoolSidecar = %d, %v", n, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(raw[:8]) != poolSidecarMagic {
		t.Fatalf("magic = %q", raw[:8])
	}
}
