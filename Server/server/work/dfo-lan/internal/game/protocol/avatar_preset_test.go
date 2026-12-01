package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
)

// officialAvatarPresetList 是官方 noti1585 的真实包体（624 字节）。
//
// 来源两处、**内容完全一致**：
//   - 115/analysis/captures/official_20261002/20261002-211855_192_168_1_31_DFO_exe/frames.jsonl
//     （op=1585，10 帧全同）
//   - 桌面 official_20261009-223033_live/session_{s3,s6,s30}_s2c.txt（各 1 帧，size=640/body=624）
const officialAvatarPresetList = "" +
	"0101010B0000004E657720507265736574730C00000000000000000000000000" +
	"0000000000000000000000000000000000000000000000000000000000000000" +
	"0000000000010000000000000000000000000000000000000000000000000000" +
	"0000000000000000000000000000000000000000000000020000000000000000" +
	"0000000000000000000000000000000000000000000000000000000000000000" +
	"0000000000000000000300000000000000000000000000000000000000000000" +
	"0000000000000000000000000000000000000000000000000000000400000000" +
	"0000000000000000000000000000000000000000000000000000000000000000" +
	"0000000000000000000000000005000000000000000000000000000000000000" +
	"0000000000000000000000000000000000000000000000000000000000000006" +
	"0000000000000000000000000000000000000000000000000000000000000000" +
	"0000000000000000000000000000000000070000000000000000000000000000" +
	"0000000000000000000000000000000000000000000000000000000000000000" +
	"0000000800000000000000000000000000000000000000000000000000000000" +
	"0000000000000000000000000000000000000000000900000000000000000000" +
	"0000000000000000000000000000000000000000000000000000000000000000" +
	"000000000000000A000000000000000000000000000000000000000000000000" +
	"000000000000000000000000000000000000000000000000000B000000000000" +
	"0000000000000000000000000000000000000000000000000000000000000000" +
	"00000000000000000000000000000000"

// TestAvatarPresetListMatchesOfficial 是这套编码器的硬判据：官方默认档位
// （1 页 / 页名 "New Presets" / 每页 12 条）下必须与官方帧**逐字节相同**。
func TestAvatarPresetListMatchesOfficial(t *testing.T) {
	want, err := hex.DecodeString(strings.ToUpper(strings.ReplaceAll(officialAvatarPresetList, "\n", "")))
	if err != nil {
		t.Fatalf("official fixture is not valid hex: %v", err)
	}
	if len(want) != 624 {
		t.Fatalf("official fixture length = %d, want 624", len(want))
	}
	got, err := AvatarPresetList(OfficialAvatarPresetPages)
	if err != nil {
		t.Fatalf("AvatarPresetList: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("AvatarPresetList(%d) mismatch\n got %d bytes: %X\nwant %d bytes: %X",
			OfficialAvatarPresetPages, len(got), got, len(want), want)
	}
}

// TestAvatarPresetListPages 锁住"页数"语义：第 2 字节是页签数，每页结构完整重复，
// 帧长 = 2 + pages*617 + 5。
func TestAvatarPresetListPages(t *testing.T) {
	const pageSize = 1 + 4 + len(AvatarPresetPageName) + 1 + int(OfficialAvatarPresetRecordsPerPage)*avatarPresetRecordSize
	for _, pages := range []byte{1, 2, 3, MaxAvatarPresetPages} {
		body, err := AvatarPresetList(pages)
		if err != nil {
			t.Fatalf("AvatarPresetList(%d): %v", pages, err)
		}
		if want := 2 + int(pages)*pageSize + avatarPresetListTrailer; len(body) != want {
			t.Fatalf("pages=%d length = %d, want %d", pages, len(body), want)
		}
		if body[0] != 1 {
			t.Fatalf("pages=%d current page index = %d, want 1", pages, body[0])
		}
		if body[1] != pages {
			t.Fatalf("pages=%d page count byte = %d", pages, body[1])
		}
		// 每页起点都是同样的官方页结构：长度 11 + 页名 + 条目数 12。
		// 状态字节写页号（1 起）：客户端 noti1585 handler 用它做页对象匹配键，
		// 恒写 1 会让 2..N 页的改名 ACK 找不到页对象（只有预设1能实时改名）。
		for p := 0; p < int(pages); p++ {
			base := 2 + p*pageSize
			if body[base] != byte(p+1) {
				t.Fatalf("pages=%d page %d state = %d, want %d", pages, p, body[base], p+1)
			}
			if got := string(body[base+5 : base+5+len(AvatarPresetPageName)]); got != AvatarPresetPageName {
				t.Fatalf("pages=%d page %d name = %q", pages, p, got)
			}
			if body[base+pageSize-1-int(OfficialAvatarPresetRecordsPerPage)*avatarPresetRecordSize] != OfficialAvatarPresetRecordsPerPage {
				t.Fatalf("pages=%d page %d record count byte wrong", pages, p)
			}
		}
	}
}

// TestAvatarPresetListRecordTemplateOffset 锁死 50B 记录里槽序号与模板号的位置。
// 反汇编 0x14335a230：记录 [0] 由 ReadU8 读进 esi 写入槽位对象 +0x1c（排序键），
// 记录 [1:17] 由四次读包movups 到 +0x20；预览 0x1410c5744 从 +0x20 读模板号。
// 曾经把模板号写进 [0:4] 覆盖槽序号，导致所有预设装扮都看不到。
func TestAvatarPresetListRecordTemplateOffset(t *testing.T) {
	const tmpl = uint32(101552333)
	items := map[string][]uint32{"1": {tmpl}}
	body, err := AvatarPresetListWithItems(1, nil, items)
	if err != nil {
		t.Fatalf("AvatarPresetListWithItems: %v", err)
	}
	base := 2 + 1 + 4 + len(AvatarPresetPageName) + 1 // 帧头 + 页状态/名/条目数
	rec := body[base : base+avatarPresetRecordSize]
	if rec[0] != 0 {
		t.Fatalf("record[0] slot index = %d, want 0", rec[0])
	}
	if got := binary.LittleEndian.Uint32(rec[1:5]); got != tmpl {
		t.Fatalf("record[1:5] template = %d, want %d", got, tmpl)
	}
	if got := binary.LittleEndian.Uint32(rec[5:9]); got != tmpl {
		t.Fatalf("record[5:9] template = %d, want %d", got, tmpl)
	}
	if got := binary.LittleEndian.Uint32(rec[13:17]); got != tmpl {
		t.Fatalf("record[13:17] template = %d, want %d", got, tmpl)
	}
	// 第 2 条记录槽序号必须还是 1，不能被模板号污染。
	rec2 := body[base+avatarPresetRecordSize : base+2*avatarPresetRecordSize]
	if rec2[0] != 1 {
		t.Fatalf("record[0] slot index = %d, want 1", rec2[0])
	}
}

func TestAvatarPresetListRejectsOutOfRange(t *testing.T) {
	for _, pages := range []byte{0, MaxAvatarPresetPages + 1} {
		if _, err := AvatarPresetList(pages); err == nil {
			t.Fatalf("AvatarPresetList(%d) accepted", pages)
		}
	}
}
