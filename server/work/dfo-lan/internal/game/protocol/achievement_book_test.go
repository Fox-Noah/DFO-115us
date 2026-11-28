package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// Captured CMD1983 request: op=1, book=400, 8 zero reserved bytes.
func TestDecodeAchievementsRequest(t *testing.T) {
	p, _ := hex.DecodeString("01000000900100000000000000000000")
	r, e := DecodeAchievementsRequest(p)
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	if r.Op != 1 || r.Book != 400 {
		t.Fatalf("request %+v", r)
	}
	for _, bad := range [][]byte{nil, make([]byte, 12), make([]byte, 17), bytes.Repeat([]byte{1}, 16)} {
		if _, e := DecodeAchievementsRequest(bad); e == nil {
			t.Fatalf("malformed request %x accepted", bad)
		}
	}
}

// The S2C1983 reply is 33 + 20*count bytes: the captured header fields
// (u8 1, u32 2, u32 1, u32 1, totalPoints, book, 1, bookPoints, rowCount)
// then rows sorted by id with the reserved u32 zeroed.
func TestEncodeAchievementsReply(t *testing.T) {
	rows := []AchievementEntry{
		{ID: 4, Flag: 2, Value: 1, Timestamp: 0x66aa55},
		{ID: 9, Flag: 1, Value: 3},
	}
	p := EncodeAchievementsReply(100, 4660, 285, rows)
	if len(p) != 33+2*20 {
		t.Fatalf("reply length %d, want 73", len(p))
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(p[off:]) }
	if p[0] != 1 || u(1) != 2 || u(5) != 1 || u(9) != 1 || u(13) != 4660 || u(17) != 100 || u(21) != 1 || u(25) != 285 || u(29) != 2 {
		t.Fatalf("header %x", p[:33])
	}
	if u(33) != 4 || u(37) != 2 || u(41) != 1 || u(45) != 0 || u(49) != 0x66aa55 {
		t.Fatalf("row0 %x", p[33:53])
	}
	if u(53) != 9 || u(57) != 1 || u(61) != 3 || u(65) != 0 || u(69) != 0 {
		t.Fatalf("row1 %x", p[53:73])
	}
}

// CMD1984: 4-byte request, 12-byte reply (u8 1 + u32 level + 7-byte tail).
func TestReputationRoundTrip(t *testing.T) {
	if v, e := DecodeReputationRequest([]byte{0x21, 0, 0, 0}); e != nil || v != 33 {
		t.Fatalf("request v=%d err=%v", v, e)
	}
	if _, e := DecodeReputationRequest([]byte{0x21, 0, 0}); e == nil {
		t.Fatal("short request accepted")
	}
	p := EncodeReputationReply(33)
	if len(p) != 12 || p[0] != 1 || binary.LittleEndian.Uint32(p[1:]) != 33 {
		t.Fatalf("reply %x", p)
	}
}

// NOTI345 empty login form is exactly 32 bytes: u32 0 + 4 zero u32 + stamp
// + zero padding.
func TestEncodeAchievementListEmpty(t *testing.T) {
	p := EncodeAchievementList(nil)
	if len(p) != 32 {
		t.Fatalf("empty list %d bytes, want 32", len(p))
	}
	for i, b := range p {
		if b != 0 {
			t.Fatalf("byte %d = %d, want zero padding", i, b)
		}
	}
}

// The full snapshot carries the proven A section (two (1,1,total) rows then
// one (book,1,points) row per book) plus insertion-ordered B rows and the
// 0xffffffff + u16/f32 tail; the decoder must round-trip it.
func TestSnapshotWithGroupsRoundTrip(t *testing.T) {
	groups := [][3]uint32{{1, 1, 60}, {1, 1, 60}, {100, 1, 40}, {200, 1, 20}}
	entries := []AchievementEntry{
		{ID: 5502001, Flag: 2, Value: 20, Timestamp: 12345},
		{ID: 1101035, Flag: 1, Value: 7},
	}
	p, e := EncodeAchievementsDataSnapshotWithGroups(groups, entries)
	if e != nil {
		t.Fatalf("encode: %v", e)
	}
	d, e := DecodeAchievementsData(p)
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	if len(d.Groups) != 4 || d.Groups[0] != [3]uint32{1, 1, 60} || d.Groups[3] != [3]uint32{200, 1, 20} {
		t.Fatalf("groups %+v", d.Groups)
	}
	if len(d.Entries) != 2 || d.Entries[0].ID != 5502001 || d.Entries[0].Flag != 2 || d.Entries[0].Timestamp != 12345 {
		t.Fatalf("entries %+v", d.Entries)
	}
	if len(d.Tail) != achievementSnapshotTail {
		t.Fatalf("tail %d bytes, want %d", len(d.Tail), achievementSnapshotTail)
	}
}
