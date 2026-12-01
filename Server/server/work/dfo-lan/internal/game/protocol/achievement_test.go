package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// Capture fixtures, sessions gf115-20260921-longflow and gf115-20260928-093634
// (plaintext bodies, no keys and no account data). They are decode-only
// evidence: this server never replays an official body as a canned success.
const (
	captureAchievementTriggerRequest = "85190000010000000000000000000000"
	captureAchievementTriggerReply   = "0185190000f30100000000069c293a42"
	captureAchievementsIncremental   = "0000000001000000ebcc100001000000020000000000000000000000ffffffff0000000000003092c85c420000000000"
)

func achievementMustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, e := hex.DecodeString(s)
	if e != nil {
		t.Fatalf("fixture: %v", e)
	}
	return b
}

func TestDecodeAchievementTriggerCapture(t *testing.T) {
	r, e := DecodeAchievementTrigger(achievementMustHex(t, captureAchievementTriggerRequest))
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	if r.AchievementID != 6533 || r.Step != 1 || r.Reserved0 != 0 || r.Reserved1 != 0 {
		t.Fatalf("unexpected request %+v", r)
	}
}

func TestDecodeAchievementTriggerRejects(t *testing.T) {
	cases := map[string]string{
		"short":      "8519000001000000",
		"long":       "8519000001000000000000000000000000",
		"zero id":    "00000000010000000000000000000000",
		"reserved":   "85190000010000000100000000000000",
		"reserved 2": "85190000010000000000000001000000",
	}
	for name, body := range cases {
		if _, e := DecodeAchievementTrigger(achievementMustHex(t, body)); e == nil {
			t.Fatalf("%s: expected rejection", name)
		}
	}
}

func TestAchievementTriggerSuccessMatchesCapturePrefix(t *testing.T) {
	req, e := DecodeAchievementTrigger(achievementMustHex(t, captureAchievementTriggerRequest))
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	got, e := AchievementTriggerSuccess(req, 499)
	if e != nil {
		t.Fatalf("encode: %v", e)
	}
	want := achievementMustHex(t, captureAchievementTriggerReply)
	if len(got) != len(want) {
		t.Fatalf("length %d, capture %d", len(got), len(want))
	}
	// bytes 0..10 are the proven fields; 11..15 are the per-packet varying tail
	// whose consumer is unproven, so this encoder emits zeros there.
	if !bytes.Equal(got[:11], want[:11]) {
		t.Fatalf("proven prefix mismatch\n got %x\nwant %x", got[:11], want[:11])
	}
}

func TestDecodeAchievementsDataIncrementalCapture(t *testing.T) {
	data, e := DecodeAchievementsData(achievementMustHex(t, captureAchievementsIncremental))
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	if len(data.Groups) != 0 || len(data.Entries) != 1 {
		t.Fatalf("groups=%d entries=%d", len(data.Groups), len(data.Entries))
	}
	if data.Entries[0].ID != 1101035 || data.Entries[0].Flag != 1 || data.Entries[0].Value != 2 || data.Entries[0].Timestamp != 0 {
		t.Fatalf("unexpected entry %+v", data.Entries[0])
	}
	// 增量尾部 = marker 后 16B（逐包字段未证，原样透传）。
	if len(data.Tail) != 16 {
		t.Fatalf("incremental tail %d, want 16", len(data.Tail))
	}
}

func TestEncodeAchievementsDataIncrementalRoundTrip(t *testing.T) {
	data, e := DecodeAchievementsData(achievementMustHex(t, captureAchievementsIncremental))
	if e != nil {
		t.Fatalf("decode capture: %v", e)
	}
	p, e := EncodeAchievementsDataIncremental(data.Entries)
	if e != nil {
		t.Fatalf("encode: %v", e)
	}
	if len(p) != 48 {
		t.Fatalf("incremental length %d, capture shows 48", len(p))
	}
	out, e := DecodeAchievementsData(p)
	if e != nil || len(out.Entries) != 1 || out.Entries[0] != data.Entries[0] {
		t.Fatalf("round trip out=%+v err=%v", out.Entries, e)
	}
	// Same id/flag/value fields as the observed row; only the unproven
	// per-packet tail field differs, because this encoder emits zeros there.
	want := achievementMustHex(t, captureAchievementsIncremental)
	if !bytes.Equal(p[:38], want[:38]) || !bytes.Equal(p[43:], want[43:]) {
		t.Fatalf("proven bytes mismatch\n got %x\nwant %x", p, want)
	}
	if _, e := EncodeAchievementsDataIncremental([]AchievementEntry{{ID: 5502001, Flag: 1, Value: 22}}); e != nil {
		t.Fatalf("encode other entry: %v", e)
	}
}

func TestEncodeAchievementsDataIncrementalRejects(t *testing.T) {
	if _, e := EncodeAchievementsDataIncremental(nil); e == nil {
		t.Fatal("empty incremental accepted")
	}
	if _, e := EncodeAchievementsDataIncremental([]AchievementEntry{{ID: 1, Flag: 1}, {ID: 2, Flag: 1}}); e == nil {
		t.Fatal("two-entry incremental accepted")
	}
	if _, e := EncodeAchievementsDataIncremental([]AchievementEntry{{ID: 0, Flag: 1, Value: 1}}); e == nil {
		t.Fatal("zero id accepted")
	}
	if _, e := EncodeAchievementsDataIncremental([]AchievementEntry{{ID: 1, Value: 1}}); e == nil {
		t.Fatal("zero flag accepted")
	}
}

// 官方快照 = u32 countA + A×12B + u32 countB + B×20B + 0xffffffff + u16 + f32。
// 本端没有 A 段对应的状态，快照恒发空 A 段：构造一个含 A 行的官方形态样本
// 验证解码，再验证本端编码的全部落 B 段。
func TestEncodeAchievementsDataSnapshotOfficialShape(t *testing.T) {
	entries := make([]AchievementEntry, 0, 133)
	for i := 1; i <= 133; i++ {
		entries = append(entries, AchievementEntry{ID: uint32(i * 100), Flag: 1, Value: uint32(i)})
	}
	p, e := EncodeAchievementsDataSnapshot(entries)
	if e != nil {
		t.Fatalf("encode: %v", e)
	}
	wantLen := 8 + 133*achievementEntryWidth + achievementEndMarkerWidth + achievementSnapshotTail
	if len(p) != wantLen {
		t.Fatalf("snapshot length %d, want %d (countA=0, %d B rows, marker, u16+f32)", len(p), wantLen, 133)
	}
	if binary.LittleEndian.Uint32(p[0:]) != 0 || binary.LittleEndian.Uint32(p[4:]) != 133 {
		t.Fatalf("header countA=%d countB=%d", binary.LittleEndian.Uint32(p[0:]), binary.LittleEndian.Uint32(p[4:]))
	}
	if binary.LittleEndian.Uint32(p[8+133*achievementEntryWidth:]) != 0xFFFFFFFF {
		t.Fatal("missing end marker")
	}
	if !bytes.Equal(p[len(p)-6:], []byte{0, 0, 0, 0, 0, 0}) {
		t.Fatalf("snapshot tail %x", p[len(p)-6:])
	}
	out, e := DecodeAchievementsData(p)
	if e != nil || len(out.Groups) != 0 || len(out.Entries) != 133 || len(out.Tail) != 6 {
		t.Fatalf("round trip groups=%d entries=%d tail=%d err=%v", len(out.Groups), len(out.Entries), len(out.Tail), e)
	}
	for i, it := range out.Entries {
		if it != entries[i] {
			t.Fatalf("entry %d: %+v != %+v", i, it, entries[i])
		}
	}
}

func TestDecodeAchievementsDataOfficialSnapshotWithGroups(t *testing.T) {
	// 手工构造官方两段形态：1 行 A 段 (1,1,4625) + 2 行 B 段（flag=1 与
	// flag=2+ts）+ marker + u16 + f32。
	p := add32(nil, 1)
	p = add32(p, 1)
	p = add32(p, 1)
	p = add32(p, 4625)
	p = add32(p, 2)
	p = add32(p, 7)
	p = add32(p, 1)
	p = add32(p, 18)
	p = add32(p, 0)
	p = add32(p, 0)
	p = add32(p, 44)
	p = add32(p, 2)
	p = add32(p, 30)
	p = add32(p, 0)
	p = add32(p, 1736978400)
	p = add32(p, 0xFFFFFFFF)
	p = add16(p, 0)
	p = append(p, 0, 0, 0, 0)
	data, e := DecodeAchievementsData(p)
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	if len(data.Groups) != 1 || data.Groups[0] != [3]uint32{1, 1, 4625} {
		t.Fatalf("groups %+v", data.Groups)
	}
	if len(data.Entries) != 2 || data.Entries[0].ID != 7 || data.Entries[1].Flag != 2 || data.Entries[1].Timestamp != 1736978400 {
		t.Fatalf("entries %+v", data.Entries)
	}
	if len(data.Tail) != 6 {
		t.Fatalf("snapshot tail %d, want 6", len(data.Tail))
	}
}

func TestEncodeAchievementsDataSnapshotEmpty(t *testing.T) {
	p, e := EncodeAchievementsDataSnapshot(nil)
	if e != nil {
		t.Fatalf("encode: %v", e)
	}
	want := 8 + achievementEndMarkerWidth + achievementSnapshotTail
	if len(p) != want {
		t.Fatalf("empty snapshot length %d, want %d", len(p), want)
	}
	out, e := DecodeAchievementsData(p)
	if e != nil || len(out.Groups) != 0 || len(out.Entries) != 0 {
		t.Fatalf("empty snapshot %+v err=%v", out, e)
	}
}

func TestDecodeAchievementsDataRejects(t *testing.T) {
	cases := map[string]string{
		"short header":    "000000000100",
		"a overrun":       "0200000001000000010000000100000012110000ffffffff00000000",
		"b overrun":       "0000000002000000ebcc100001000000020000000000000000000000ffffffff00000000",
		"zero id":         "00000000010000000000000001000000020000000000000000000000ffffffff00000000",
		"reserved dword":  "0000000001000000ebcc100001000000020000000100000000000000ffffffff00000000",
		"missing marker":  "0000000001000000ebcc100001000000020000000000000000000000fffffffe00000000",
		"missing tail":    "0000000001000000ebcc100001000000020000000000000000000000ffffffff0000",
	}
	for name, body := range cases {
		if _, e := DecodeAchievementsData(achievementMustHex(t, body)); e == nil {
			t.Fatalf("%s: expected rejection", name)
		}
	}
}
