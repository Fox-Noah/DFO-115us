package protocol

import "testing"

func TestMagicSealChangeNativeContract(t *testing.T) {
	p := []byte{10, 0, 3, 0, 0, 2, 0, 0}
	r, err := DecodeMagicSealChange(p)
	if err != nil || r.Slot != 10 || r.Space != 3 || r.Option != 2 {
		t.Fatal(r, err)
	}
	for _, bad := range [][]byte{p[:5], {10, 0, 4, 0, 0, 1}, {10, 0, 0, 1, 0, 1}, {10, 0, 0, 0, 0, 3}, {10, 0, 0, 0, 0, 1, 1}} {
		if _, err := DecodeMagicSealChange(bad); err == nil {
			t.Fatalf("invalid native request accepted: %x", bad)
		}
	}
}
