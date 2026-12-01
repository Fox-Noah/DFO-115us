package protocol

import "fmt"

// CardSkipCommand is the current client's CMD1426
// (ENUM_CMDPACKET_SELECT_CARD_SKIP): the client abandons the remaining
// unselected card stage.
const CardSkipCommand = 1426

// DecodeCardSkip reads a CMD1426 body.
//
// Evidence: session gf115-20260921-longflow — CMD1426 C2S seen 9 times, all
// with plaintext_length 0 (empty body). A padded 8/16-byte all-zero transport
// form is also accepted, matching DecodeCardSelection/DecodeSettlementExit;
// anything else is refused.
func DecodeCardSkip(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	if len(p) != 8 && len(p) != 16 {
		return fmt.Errorf("invalid card skip body")
	}
	for _, b := range p {
		if b != 0 {
			return fmt.Errorf("nonzero card skip padding")
		}
	}
	return nil
}
