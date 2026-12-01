// pvfpools 把二进制 Script.pvf 的 ANSI/UTF-16 名称池导出为字符串池 sidecar：
//
//	<scriptDir>/.pvf-sync/pools.bin
//
// 用途：文本源（DFO_PVF_SOURCE=scripts）不内嵌名称池，但 Type 10 (0x0A) 的 RAW token
// 仍携带「原始池偏移」。消费方（catalog/bakal_stage.go、catalog/legion_native_operations.go）
// 会手动 ResolveString(t.Value)；sidecar 让文本源的 ResolveString 与二进制逐字节同源。
//
// 池发生增长（编辑引入新字符串后）时需重跑本命令刷新 sidecar。
package pvfpools

import (
	"crypto/sha256"
	"dfolan/internal/catalog/pvf"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func Run() {
	source := flag.String("source", "", "Script.pvf（客户端受保护 PVF；只读打开）")
	clientDir := flag.String("client", "", "含 DFO.exe/sk.dat 的客户端目录（默认取 -source 的目录）")
	scriptDir := flag.String("script", "", "script/ 文本源目录；sidecar 写至 <script>/.pvf-sync/pools.bin")
	out := flag.String("out", "", "直接指定 pools.bin 输出路径（优先于 -script）")
	flag.Parse()

	if *source == "" {
		log.Fatal("pvfpools requires -source <Script.pvf>")
	}
	outPath := *out
	if outPath == "" {
		if *scriptDir == "" {
			log.Fatal("pvfpools requires -script <scriptDir> or -out <pools.bin>")
		}
		outPath = filepath.Join(*scriptDir, ".pvf-sync", "pools.bin")
	}
	client := *clientDir
	if client == "" {
		client = filepath.Dir(*source)
	}

	a, err := pvf.OpenReadOnly(pvf.Options{Path: *source, MaxBytes: 2 << 30, ClientDir: client}, "")
	if err != nil {
		log.Fatalf("open %s: %v", *source, err)
	}
	defer a.Close()

	sha, err := fileSHA256(*source)
	if err != nil {
		log.Fatalf("hash %s: %v", *source, err)
	}
	if err = os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		log.Fatal(err)
	}
	size, err := a.WritePoolSidecar(outPath, sha)
	if err != nil {
		log.Fatalf("write sidecar: %v", err)
	}
	fmt.Printf("pools.bin 已写入 %s（%d 字节）\n", outPath, size)
	fmt.Printf("  归档格式=%s 文件数=%d 内层校验和=%s\n", a.Format(), a.FileCount(), a.Snapshot().Checksum)
	fmt.Printf("  来源 Script.pvf sha256=%s\n", sha)
}

// fileSHA256 流式计算文件 SHA256（与 unpack-script 的 manifest 头 pvf-sha256 口径一致）。
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, f, make([]byte, 1<<20)); err != nil {
		return "", err
	}
	return strings.ToLower(hex.EncodeToString(h.Sum(nil))), nil
}
