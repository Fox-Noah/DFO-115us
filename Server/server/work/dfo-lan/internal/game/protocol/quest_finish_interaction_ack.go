package protocol

import "fmt"

// QuestInteractionAccepted is the CMD33 success body. Current US reader
// 145296130 consumes a u16 quest and a u32 trigger after the dispatcher result
// byte, then runs per-quest completion/UI callbacks. A NOTI291 snapshot does
// not execute those callbacks. The official 20261006 capture's remaining nine
// transport bytes are outside this reader and must not become logical fields.
func QuestInteractionAccepted(id uint16, trigger uint32) ([]byte, error) {
	if id == 0 || id == 65535 {
		return nil, fmt.Errorf("invalid quest interaction acknowledgement ID")
	}
	return add32(add16([]byte{1}, id), trigger), nil
}
