package pvf

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
)

// poolsidecar.go 实现「字符串池 sidecar」：把二进制归档的名称池导出为
// `<scriptDir>/.pvf-sync/pools.bin`，供 *ScriptSource 懒加载后用与二进制完全相同的
// runtimeStringPools.resolve 解析偏移。
//
// 为什么需要：文本源里 Type 3/6/8 的字符串已直接落成文本，但 Type 10 (0x0A) 仍以
// RAW hex 保存「原始池偏移」，消费方（catalog/bakal_stage.go、catalog/legion_native_operations.go）
// 会手动 ResolveString(t.Value)。没有池就解析不出来。sidecar 让文本源的 ResolveString
// 与二进制逐字节同源（0x0A 的 offset payload 在文本源里原样保留）。
//
// **压缩**：池实测约 495 MB（strA+strW 原始字节）。若原样落盘/载入会同时占用 495 MB 磁盘
// 与内存。这里复用归档自身的分块 zlib 机制（compressPool / runtimeStringPools.block，
// 64 KiB 块 + 16 MiB 块级 LRU），只把压缩块留在内存，按需解压。
//
// 文件布局（定长头 128 字节 + 载荷）：
//
//	magic   [8]  = "PVFPOOL1"
//	version u32  = 2
//	reserved u32 = 0
//	pvfSha  [64] = 小写 hex 的 Script.pvf SHA256（无则全 0）
//	poolA / poolW：各为一条记录，见 appendPoolRecord
//
// payloadSHA256 [32] 覆盖两条池记录；记录尾随其后。
const (
	poolSidecarMagic   = "PVFPOOL1"
	poolSidecarVersion = uint32(2)
	poolSidecarHeader  = 128
	poolSidecarMaxPool = 1 << 31
)

// exportPools 返回解密后的 ANSI/UTF-16 原始池字节（压缩态会自动展开）。
func (a *Archive) exportPools() ([]byte, []byte, error) {
	if a == nil {
		return nil, nil, fmt.Errorf("%w: archive is nil", ErrInvalidArchive)
	}
	if err := a.poolError(); err != nil {
		return nil, nil, err
	}
	if a.stringPools != nil {
		return a.stringPools.expanded()
	}
	return append([]byte(nil), a.strA...), append([]byte(nil), a.strW...), nil
}

// DumpPoolSidecar 把归档名称池序列化为 sidecar 字节。pvfSHA 是来源 Script.pvf 的
// SHA256（小写 hex，可为空），写入头部用于失效检测。
func (a *Archive) DumpPoolSidecar(pvfSHA string) ([]byte, error) {
	strA, strW, err := a.exportPools()
	if err != nil {
		return nil, err
	}
	body := make([]byte, 0, len(strA)/2+len(strW)/2+64)
	if body, err = appendPoolRecord(body, strA); err != nil {
		return nil, err
	}
	if body, err = appendPoolRecord(body, strW); err != nil {
		return nil, err
	}

	head := make([]byte, poolSidecarHeader)
	copy(head[0:8], poolSidecarMagic)
	binary.LittleEndian.PutUint32(head[8:12], poolSidecarVersion)
	sha := strings.ToLower(strings.TrimSpace(pvfSHA))
	if len(sha) != 64 || !isHex64(sha) {
		sha = ""
	}
	copy(head[16:80], sha)
	binary.LittleEndian.PutUint64(head[80:88], uint64(len(strA)))
	binary.LittleEndian.PutUint64(head[88:96], uint64(len(strW)))
	h := sha256.New()
	h.Write(body)
	copy(head[96:128], h.Sum(nil))

	out := make([]byte, 0, poolSidecarHeader+len(body))
	out = append(out, head...)
	out = append(out, body...)
	return out, nil
}

// WritePoolSidecar 把 sidecar 原子写入 path（.tmp → rename）。
func (a *Archive) WritePoolSidecar(path, pvfSHA string) (int, error) {
	data, err := a.DumpPoolSidecar(pvfSHA)
	if err != nil {
		return 0, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return 0, err
	}
	return len(data), nil
}

// appendPoolRecord 追加一条池记录：
//
//	kind u32 (0=raw, 1=blocks)
//	size u64（原始字节数）
//	raw   : size 字节
//	blocks: count u32，随后 count × (u32 len + len 字节)
func appendPoolRecord(dst, raw []byte) ([]byte, error) {
	data, pool, err := compressPool(raw)
	if err != nil {
		return nil, err
	}
	if pool == nil {
		dst = binary.LittleEndian.AppendUint32(dst, 0)
		dst = binary.LittleEndian.AppendUint64(dst, uint64(len(data)))
		return append(dst, data...), nil
	}
	dst = binary.LittleEndian.AppendUint32(dst, 1)
	dst = binary.LittleEndian.AppendUint64(dst, uint64(pool.size))
	dst = binary.LittleEndian.AppendUint32(dst, uint32(len(pool.blocks)))
	for _, b := range pool.blocks {
		dst = binary.LittleEndian.AppendUint32(dst, uint32(len(b)))
		dst = append(dst, b...)
	}
	return dst, nil
}

// readPoolRecord 解析一条池记录，返回 (raw, compressedPool, 下一偏移)。
// raw 与 compressedPool 恰有一个非 nil（small 池走 raw）。
func readPoolRecord(data []byte, off int) ([]byte, *compressedPool, int, error) {
	if off+12 > len(data) {
		return nil, nil, 0, fmt.Errorf("%w: pool record header truncated", ErrInvalidArchive)
	}
	kind := binary.LittleEndian.Uint32(data[off : off+4])
	size := binary.LittleEndian.Uint64(data[off+4 : off+12])
	off += 12
	if size > poolSidecarMaxPool {
		return nil, nil, 0, fmt.Errorf("%w: pool record size too large", ErrInvalidArchive)
	}
	switch kind {
	case 0:
		if off+int(size) > len(data) {
			return nil, nil, 0, fmt.Errorf("%w: raw pool truncated", ErrInvalidArchive)
		}
		return data[off : off+int(size)], nil, off + int(size), nil
	case 1:
		if off+4 > len(data) {
			return nil, nil, 0, fmt.Errorf("%w: block count truncated", ErrInvalidArchive)
		}
		count := int(binary.LittleEndian.Uint32(data[off : off+4]))
		off += 4
		if count <= 0 || count > poolSidecarMaxPool/stringPoolBlockSize+1 {
			return nil, nil, 0, fmt.Errorf("%w: implausible block count %d", ErrInvalidArchive, count)
		}
		blocks := make([][]byte, 0, count)
		for i := 0; i < count; i++ {
			if off+4 > len(data) {
				return nil, nil, 0, fmt.Errorf("%w: block length truncated", ErrInvalidArchive)
			}
			n := int(binary.LittleEndian.Uint32(data[off : off+4]))
			off += 4
			if n < 0 || off+n > len(data) {
				return nil, nil, 0, fmt.Errorf("%w: block %d truncated", ErrInvalidArchive, i)
			}
			blocks = append(blocks, data[off:off+n])
			off += n
		}
		return nil, &compressedPool{size: int(size), blocks: blocks}, off, nil
	default:
		return nil, nil, 0, fmt.Errorf("%w: pool record kind %d", ErrInvalidArchive, kind)
	}
}

// decodePoolSidecar 校验并构造池。返回 (pvfSha, pools, sizeA, sizeW)。
func decodePoolSidecar(data []byte) (string, *runtimeStringPools, int, int, error) {
	if len(data) < poolSidecarHeader {
		return "", nil, 0, 0, fmt.Errorf("%w: pool sidecar too short", ErrInvalidArchive)
	}
	if string(data[0:8]) != poolSidecarMagic {
		return "", nil, 0, 0, fmt.Errorf("%w: pool sidecar magic mismatch", ErrInvalidArchive)
	}
	if v := binary.LittleEndian.Uint32(data[8:12]); v != poolSidecarVersion {
		return "", nil, 0, 0, fmt.Errorf("%w: pool sidecar version %d", ErrInvalidArchive, v)
	}
	h := sha256.New()
	h.Write(data[poolSidecarHeader:])
	if !equal32(h.Sum(nil), data[96:128]) {
		return "", nil, 0, 0, fmt.Errorf("%w: pool sidecar checksum mismatch", ErrInvalidArchive)
	}
	sha := strings.TrimRight(string(data[16:80]), "\x00")
	wantA := int(binary.LittleEndian.Uint64(data[80:88]))
	wantW := int(binary.LittleEndian.Uint64(data[88:96]))

	rawA, poolA, off, err := readPoolRecord(data, poolSidecarHeader)
	if err != nil {
		return "", nil, 0, 0, err
	}
	rawW, poolW, off, err := readPoolRecord(data, off)
	if err != nil {
		return "", nil, 0, 0, err
	}
	if off != len(data) {
		return "", nil, 0, 0, fmt.Errorf("%w: pool sidecar trailing bytes", ErrInvalidArchive)
	}
	sizeA, sizeW := len(rawA), len(rawW)
	if poolA != nil {
		sizeA = poolA.size
	}
	if poolW != nil {
		sizeW = poolW.size
	}
	if sizeA != wantA || sizeW != wantW {
		return "", nil, 0, 0, fmt.Errorf("%w: pool sidecar size mismatch (%d/%d want %d/%d)", ErrInvalidArchive, sizeA, sizeW, wantA, wantW)
	}
	return sha, newBlockRuntimeStringPools(rawA, poolA, rawW, poolW), sizeA, sizeW, nil
}

func equal32(a, b []byte) bool {
	if len(a) != 32 || len(b) != 32 {
		return false
	}
	for i := 0; i < 32; i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// LoadPoolSidecar 从文件读取并解析 sidecar。
func LoadPoolSidecar(path string) (pvfSHA string, pools *runtimeStringPools, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil, err
	}
	sha, pools, _, _, err := decodePoolSidecar(data)
	return sha, pools, err
}
