package protocol

// FollowerInfo is the 20-byte NOTI2418 SET_FOLLOWER restore frame. Official
// login and entry bursts carry this constant body — u8 flag, three zero u32
// fields, a constant u32, and u32 0x40 — for an account with no follower
// override, so the same snapshot is emitted verbatim.
func FollowerInfo() []byte {
	p := append([]byte{1}, make([]byte, 11)...)
	p = add32(p, 0x493f72f4)
	return add32(p, 0x40)
}
