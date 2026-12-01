package protocol

import "fmt"

// EmptyBlacklist answers the client's blacklist query with an empty list.
//
// Request (command 120, ENUM_CMDPACKET_REQUEST_BLACKLIST): no body at all.
// The sender at 0x146cf33a7 calls begin and goes straight to send, and every
// observed frame is a bare 13-byte header. 120 is one of the body-0 commands
// listed in cmd/wireprobe/main.go alongside 7, 42, 63, 67 and 1301.
//
// Success handler 0x14528b9b0: after the result flag it reads a **u16** entry
// count into [rsp+0x28] (helper 0x146ea1920) and loops that many times over
// per-entry bytes, so a zero count skips every nested record and the client
// renders an empty blacklist. This build keeps no blacklist, so zero is also
// the truthful answer rather than a placeholder.
//
// Body shape: {result=1} + u16 count(0) = 3 bytes.
func EmptyBlacklist(request []byte) ([]byte, error) {
	if len(request) != 0 {
		return nil, fmt.Errorf("blacklist request must be empty, got %d bytes", len(request))
	}
	return []byte{1, 0, 0}, nil
}
