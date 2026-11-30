package protocol

import "fmt"

// PartyTownVitals115 supplies the town status bars after the party roster.
// Empty roster seats have no actor row.
func PartyTownVitals115(seats []uint16) ([]byte, error) {
	if len(seats) < 1 || len(seats) > 8 {
		return nil, fmt.Errorf("invalid party vitals count")
	}
	p := []byte{0}
	seen := make(map[uint16]bool, len(seats))
	for _, actor := range seats {
		if actor == 0 {
			continue
		}
		if actor == 65535 || seen[actor] {
			return nil, fmt.Errorf("invalid party vitals identity")
		}
		seen[actor] = true
		p[0]++
		p = append(p, byte(actor), byte(actor>>8), 100, 0, 0, 0)
	}
	return p, nil
}
