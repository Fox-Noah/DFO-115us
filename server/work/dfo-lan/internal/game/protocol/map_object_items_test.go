package protocol

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestMapObjectItemNativeWireFields(t *testing.T) {
	plain, err := StartMap(StartMapState{Map: 10})
	if err != nil {
		t.Fatal(err)
	}
	body, err := StartMap(StartMapState{Map: 10, ObjectItems: []MapObjectItem{{Source: 2, Object: 100, Template: 3341, Amount: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := hex.DecodeString("0102640000000d0d00000100000000000000000000000000ff")
	if got := body[len(plain)-4:]; hex.EncodeToString(got) != hex.EncodeToString(want) {
		t.Fatalf("native item record: %x", got)
	}
	if binary.LittleEndian.Uint32(body[39:]) != 100 {
		t.Fatal("UID cursor differs from native reader")
	}
	if _, err = StartMap(StartMapState{Map: 10, ReuseRoom: true, ObjectItems: []MapObjectItem{{Object: 1, Template: 3341, Amount: 1}}}); err == nil {
		t.Fatal("reinitialized cached room")
	}
}
