package protocol

import (
	"encoding/binary"
	"testing"
)

func TestDecodeEnchantStoreRequest_Captured(t *testing.T) {
	// gf115_20261006-175258 frame ~31990: scroll 10015129, target slot 10,
	// card slot 234, mode byte matching the recipe's [int data] 2.
	body := []byte{
		0x27, 0xdd, 0x99, 0xd1, 0x98, 0x00, 0x02, 0x00,
		0x0a, 0x00, 0x00, 0xea, 0x00, 0x00, 0x00, 0x00,
	}
	r, e := DecodeEnchantStoreRequest(body)
	if e != nil {
		t.Fatal(e)
	}
	if r.StoreRef != 0xdd27 || r.RecipeID != 10015129 || r.Mode != 2 ||
		r.TargetSlot != 10 || r.CardSlot != 234 {
		t.Fatalf("decoded %+v", r)
	}
	if _, e = DecodeEnchantStoreRequest(body[:15]); e == nil {
		t.Fatal("short request accepted")
	}
	bad := append([]byte(nil), body...)
	bad[13] = 1
	if _, e = DecodeEnchantStoreRequest(bad); e == nil {
		t.Fatal("nonzero padding accepted")
	}
}

func TestEnchantStoreSuccess_Layout(t *testing.T) {
	// Captured reply: 01 01 23 0e 00 00 00 2a 01 00 00 01 00 00 00 00 00 00 00
	// plus a 5-byte tail the client reader never consumes.
	body, e := EnchantStoreSuccess(3619, 298, 1)
	if e != nil {
		t.Fatal(e)
	}
	if len(body) != 24 {
		t.Fatalf("reply length %d", len(body))
	}
	if body[0] != 1 || body[1] != 1 {
		t.Fatalf("status bytes %x", body[:2])
	}
	if got := binary.LittleEndian.Uint32(body[2:6]); got != 3619 {
		t.Fatalf("card field %d", got)
	}
	if body[6] != 0 {
		t.Fatal("reserved byte nonzero")
	}
	if got := binary.LittleEndian.Uint32(body[7:11]); got != 298 {
		t.Fatalf("endurance field %d", got)
	}
	if got := binary.LittleEndian.Uint32(body[11:15]); got != 1 {
		t.Fatalf("level field %d", got)
	}
	if got := binary.LittleEndian.Uint32(body[15:19]); got != 0 {
		t.Fatalf("result list field %d", got)
	}
	if _, e = EnchantStoreSuccess(0, 298, 1); e == nil {
		t.Fatal("zero card accepted")
	}
}
