package protocol

// WithDungeonRunLevel appends the local LVL1 extension after the complete
// native N28 body, before cipher alignment padding. DNFUI observes the
// extension without advancing the native reader and binds its scope after
// the handler returns. Ordinary and Forest bodies retain their layout.
// Zero leaves native per-floor level selection in charge and sends no trailer.
func WithDungeonRunLevel(body []byte, level uint32) []byte {
	if level == 0 {
		return body
	}
	p := make([]byte, len(body), len(body)+8)
	copy(p, body)
	return add32(add32(p, 0x314c564c), level)
}
