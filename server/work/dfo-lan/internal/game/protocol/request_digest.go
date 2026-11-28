package protocol

import "fmt"

// requireRequestBytes checks only bytes the current decoder actually consumes.
// Native folded digests and transport tail bytes do not qualify gameplay.
func requireRequestBytes(p []byte, semantic int) error {
	if semantic < 0 || len(p) < semantic {
		return fmt.Errorf("truncated request body")
	}
	return nil
}
