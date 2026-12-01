package protocol

import "testing"

func TestPartyConnectionRoutesSelectNativeTCPOnlyForZeroPaths(t *testing.T) {
	present := [8]bool{true, true, false, true}
	paths := [8]byte{0, 2}
	body, err := PartyConnectionRoutes115(present, 0, paths, 0x09)
	if err != nil || len(body) != 17 || body[0] != 0x09 || body[3] != 2 || body[4] != 1 || body[7] != 0 || body[8] != 1 {
		t.Fatalf("mixed native routes: %x %v", body, err)
	}
	for _, mask := range []byte{0, 1, 8, 13} {
		if _, err := PartyConnectionRoutes115(present, 0, paths, mask); err == nil {
			t.Fatalf("accepted unusable TCP route mask %#x", mask)
		}
	}
	paths[1] = 4
	if _, err := PartyConnectionRoutes115(present, 0, paths, 0x0b); err == nil {
		t.Fatal("candidate mask 4 confused with TCP path2")
	}
}

func TestPartyConnectionCandidatePaths(t *testing.T) {
	for _, paths := range []byte{0, 1, 2, 3, 4, 255} {
		update, updateErr := PartyConnectionUpdate115(1, paths)
		final, finalErr := PartyConnectionFinalSeats115([4]bool{true, true}, 0, [4]byte{0, paths})
		if paths == 0 || paths > 3 {
			if updateErr == nil || finalErr == nil {
				t.Fatalf("accepted invalid paths %d", paths)
			}
			continue
		}
		if updateErr != nil || finalErr != nil {
			t.Fatalf("paths %d: %v %v", paths, updateErr, finalErr)
		}
		if len(update) != 6 || update[0] != 1 || update[1] != 0 || update[2] != paths || update[3] != 0 || update[4] != 0 || update[5] != 0 {
			t.Fatalf("update paths %d: %x", paths, update)
		}
		if len(final) != 17 || final[0] != 3 || final[3] != paths || final[4] != 1 {
			t.Fatalf("final paths %d: %x", paths, final)
		}
	}
}

// N2373 首字节是在位座位掩码（读者 sub_146661DA0 写 pm+0x10A878），对端行保持
// (type=2, seen=1) → 路径 1。两种反例已实机否证：首字节 0 会让本机座位走失败分支；
// 对端行改 (0,1)（路径 2）会让副本内 UDP 归零、双方都等 12s。
func TestPartyConnectionFinalCarriesInPlaceSeatMask(t *testing.T) {
	present := [4]bool{true, true}
	body, err := PartyConnectionFinalSeats115(present, 0, [4]byte{0, 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != 17 {
		t.Fatalf("N2373 must stay 17 bytes, got %d", len(body))
	}
	if body[0] != 0x03 {
		t.Fatalf("first byte must be the in-place seat mask (seats 0|1), got %#x", body[0])
	}
	if body[1] != 0 || body[2] != 0 {
		t.Fatalf("self row must stay zero, got %#x %#x", body[1], body[2])
	}
	if body[3] != 2 || body[4] != 1 {
		t.Fatalf("peer row must stay (type=2, seen=1) for path 1, got %#x %#x", body[3], body[4])
	}
	for i := 5; i < 17; i++ {
		if body[i] != 0 {
			t.Fatalf("empty seat byte %d must be zero, got %#x", i, body[i])
		}
	}
}

// 只有本机一个座位时掩码只带本机位；非相邻座位（0|2）同样逐位写入。
func TestPartyConnectionFinalSeatMaskTracksPresent(t *testing.T) {
	body, err := PartyConnectionFinalSeats115([4]bool{true, false, true, false}, 2, [4]byte{2})
	if err != nil {
		t.Fatal(err)
	}
	if body[0] != 0x05 {
		t.Fatalf("mask must be 0|2, got %#x", body[0])
	}
	if body[1+2*0] != 2 || body[2+2*0] != 1 {
		t.Fatalf("seat 0 peer row must stay (2,1): %#x %#x", body[1], body[2])
	}
	if body[1+2*2] != 0 || body[2+2*2] != 0 {
		t.Fatalf("self row (seat 2) must stay zero: %#x %#x", body[5], body[6])
	}
}
