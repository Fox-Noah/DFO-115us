package protocol

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func mustHexExpertExtraction(t *testing.T, s string) []byte {
	t.Helper()
	b, e := hex.DecodeString(s)
	if e != nil {
		t.Fatalf("hex: %v", e)
	}
	return b
}

// Capture gf115_20261006-175258: the extraction-machine request for bag slot
// 11 is sixteen bytes with the slot as a u32 at offset 4.
func TestDecodeExpertExtractionRequestGolden(t *testing.T) {
	r, e := DecodeExpertExtraction(mustHexExpertExtraction(t, "014200000b0000000000000000000000"))
	if e != nil {
		t.Fatalf("decode: %v", e)
	}
	if r.Mode != 0x01 || r.Tool != 0x42 || r.Slot != 11 {
		t.Fatalf("unexpected request %+v", r)
	}
}

func TestDecodeExpertExtractionRejectsBadBodies(t *testing.T) {
	for _, p := range [][]byte{
		nil,                                    // short
		mustHexExpertExtraction(t, "01420000"), // no slot
		mustHexExpertExtraction(t, "01420000000000000000000000000000"), // slot 0
		mustHexExpertExtraction(t, "014200000b0000000000000001000000"), // nonzero pad
	} {
		if _, e := DecodeExpertExtraction(p); e == nil {
			t.Fatalf("expected decode failure for %x", p)
		}
	}
}

// The observed 32-byte reply for slot 11: solvent (3227) to bag slot 233 and
// low elemental crystal (3166) to bag slot 123, one each. The trailing seven
// bytes are the unread random stamp other loot replies carry; the encoder
// keeps them zeroed, so the test anchors the meaningful prefix and the frame
// length only.
func TestExpertExtractionSuccessGolden(t *testing.T) {
	got, e := ExpertExtractionSuccess(11, []DisjointRewardEntry{
		{Slot: 233, Template: 3227, Count: 1},
		{Slot: 123, Template: 3166, Count: 1},
	})
	if e != nil {
		t.Fatalf("encode: %v", e)
	}
	if len(got) != 32 {
		t.Fatalf("extraction reply must be 32 bytes, got %d", len(got))
	}
	want := mustHexExpertExtraction(t, "01000b0002e9009b0c0000010000007b005e0c000001000000")
	if !bytes.Equal(got[:len(want)], want) {
		t.Fatalf("reply prefix mismatch:\n got %x\nwant %x", got[:len(want)], want)
	}
	if !bytes.Equal(got[len(want):], make([]byte, 32-len(want))) {
		t.Fatalf("trailer must stay zeroed, got %x", got[len(want):])
	}
}

// The solvent-only variant observed for a rarity without an additional
// result still fills the 32-byte reply frame.
func TestExpertExtractionSuccessSingleReward(t *testing.T) {
	got, e := ExpertExtractionSuccess(15, []DisjointRewardEntry{
		{Slot: 233, Template: 3227, Count: 1},
	})
	if e != nil {
		t.Fatalf("encode: %v", e)
	}
	if len(got) != 32 {
		t.Fatalf("single-reward reply must pad to 32 bytes, got %d", len(got))
	}
	want := mustHexExpertExtraction(t, "01000f0001e9009b0c000001000000")
	if !bytes.Equal(got[:len(want)], want) {
		t.Fatalf("reply prefix mismatch:\n got %x\nwant %x", got[:len(want)], want)
	}
}

func TestExpertExtractionRejectsInvalidResults(t *testing.T) {
	if _, e := ExpertExtractionSuccess(0, []DisjointRewardEntry{{Slot: 1, Template: 3227, Count: 1}}); e == nil {
		t.Fatal("slot 0 must fail")
	}
	if _, e := ExpertExtractionSuccess(11, nil); e == nil {
		t.Fatal("empty reward list must fail")
	}
}
