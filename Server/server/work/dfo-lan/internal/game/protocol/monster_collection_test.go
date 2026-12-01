package protocol

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestDecodeMonsterCollectionUpgrade(t *testing.T) {
	// Captured request: ba01000000000000 (collection 442, u32 zero tail).
	p, _ := hex.DecodeString("ba01000000000000")
	coll, err := DecodeMonsterCollectionUpgrade(p)
	if err != nil {
		t.Fatal(err)
	}
	if coll != 442 {
		t.Fatalf("collection=%d want 442", coll)
	}
	if _, err = DecodeMonsterCollectionUpgrade(p[:4]); err == nil {
		t.Fatal("short body accepted")
	}
}

func TestMonsterCollectionUpgradeReply(t *testing.T) {
	p := MonsterCollectionUpgradeReply(true, 442, 2)
	if len(p) != 16 {
		t.Fatalf("len=%d want 16", len(p))
	}
	if p[0] != 1 || binary.LittleEndian.Uint32(p[1:]) != 442 || binary.LittleEndian.Uint32(p[5:]) != 2 {
		t.Fatalf("bad reply %x", p)
	}
	if p = MonsterCollectionUpgradeReply(false, 442, 0); p[0] != 0 {
		t.Fatal("failure reply must carry status 0")
	}
}

func TestUpdateMonsterPieceData(t *testing.T) {
	// Captured: 01000000 ba010000 9f080000 05000000 + zero trailer
	want, _ := hex.DecodeString("01000000ba0100009f0800000500000000000000000000000000000000000000")
	if got := UpdateMonsterPieceData(442, 2207, 5); !bytes.Equal(got, want) {
		t.Fatalf("got %x want %x", got, want)
	}
}

func TestUpdateMonsterCollectionInfo(t *testing.T) {
	// Captured after coll 442 reached level 2:
	// ba010000 02000000 04000000 9e080000 03000000 9f080000 02000000
	// a0080000 01000000 a2080000 01000000 + 12B trailer
	got := UpdateMonsterCollectionInfo(442, 2, []MonsterCollectionPieceCount{
		{Piece: 2206, Count: 3}, {Piece: 2207, Count: 2}, {Piece: 2208, Count: 1}, {Piece: 2210, Count: 1},
	})
	if len(got) != 64 {
		t.Fatalf("len=%d want 64", len(got))
	}
	if binary.LittleEndian.Uint32(got) != 442 || binary.LittleEndian.Uint32(got[4:]) != 2 || binary.LittleEndian.Uint32(got[8:]) != 4 {
		t.Fatalf("bad header %x", got[:12])
	}
	if binary.LittleEndian.Uint32(got[12:]) != 2206 || binary.LittleEndian.Uint32(got[16:]) != 3 {
		t.Fatalf("bad first piece row %x", got[12:20])
	}
	for i, b := range got[44:] {
		if b != 0 {
			t.Fatalf("trailer byte %d nonzero", i)
		}
	}
	// 3 rows -> 36B meaningful + 12B pad = 48B, matching the other captured body.
	if got = UpdateMonsterCollectionInfo(440, 2, []MonsterCollectionPieceCount{
		{Piece: 2196, Count: 4}, {Piece: 2198, Count: 2}, {Piece: 2200, Count: 1},
	}); len(got) != 48 {
		t.Fatalf("3-row len=%d want 48", len(got))
	}
}

func TestMonsterCollectionInfo(t *testing.T) {
	got := MonsterCollectionInfo([]MonsterCollectionRecord{
		{Collection: 47, Level: 0, Pieces: []MonsterCollectionPieceCount{{Piece: 231, Count: 1}}},
		{Collection: 442, Level: 2, Pieces: []MonsterCollectionPieceCount{{Piece: 2206, Count: 3}}},
	})
	if binary.LittleEndian.Uint32(got) != 2 {
		t.Fatalf("count=%d want 2", binary.LittleEndian.Uint32(got))
	}
	if binary.LittleEndian.Uint32(got[4:]) != 47 || binary.LittleEndian.Uint32(got[8:]) != 0 || binary.LittleEndian.Uint32(got[12:]) != 1 {
		t.Fatalf("bad first record %x", got[4:16])
	}
	if len(got) != 4+20+20 {
		t.Fatalf("len=%d", len(got))
	}
}

func TestMonsterCollectionGroupRewardInfo(t *testing.T) {
	// Captured row shape: u32 group + u8 tiers + (u8 claimed,u8 tier)* + u8 flag.
	got := MonsterCollectionGroupRewardInfo([]MonsterCollectionGroupReward{
		{Group: 41, Tiers: [][2]byte{{0, 1}, {0, 2}}},
		{Group: 30, Tiers: [][2]byte{{0, 1}}},
	})
	want, _ := hex.DecodeString("02000000290000000200010002001e00000001000100")
	if !bytes.Equal(got, want) {
		t.Fatalf("got %x want %x", got, want)
	}
}
