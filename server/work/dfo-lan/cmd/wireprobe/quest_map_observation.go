package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

// Capture the logical state of frames that actually finished writing. The
// previous entry/quest logs only retained names and sizes, which cannot tell
// whether this actor's level and completed IDs were in the delivered payload.
// This observes the normal encoder and does not change packets or saved state.
func (o *connectionOutput) logQuestMapSyncWritten(p preparedPacket) {
	if o.event == nil || p.Kind != 0 || (p.ID != 37 && p.ID != 342 && p.Name != "actor_appearance_ready") {
		return
	}
	sum := sha256.Sum256(p.Payload)
	event := map[string]any{
		"kind": "quest_map_sync_written", "peer": o.peer,
		"phase": p.Name, "id": p.ID, "type": p.Kind,
		"body_bytes": len(p.Payload), "frame_bytes": len(p.Raw),
		"plain_sha256": hex.EncodeToString(sum[:]),
	}
	if len(p.Raw) >= 16 {
		event["frame_compressed"] = p.Raw[15]&1 != 0
	}
	// The affected actor has only 40 completed IDs. Bound log size for actors
	// with long histories; their count and relevant completion bits remain exact.
	if len(p.Payload) <= 2048 {
		event["plain_hex"] = hex.EncodeToString(p.Payload)
	}
	if p.ID == 37 && len(p.Payload) != 0 {
		event["level"] = p.Payload[0]
	}
	if p.ID == 342 && len(p.Payload) >= 4 {
		count := binary.LittleEndian.Uint32(p.Payload)
		event["completed_count"] = count
		event["count_matches_body"] = uint64(count)*4+4 == uint64(len(p.Payload))
		tracked := map[string]bool{"3145": false, "3155": false, "3194": false, "3195": false, "3196": false, "3279": false}
		for i := uint32(0); i < count && uint64(i)*4+8 <= uint64(len(p.Payload)); i++ {
			id := binary.LittleEndian.Uint32(p.Payload[4+i*4:])
			key := fmt.Sprint(id)
			if _, ok := tracked[key]; ok {
				tracked[key] = true
			}
		}
		event["completed_gates"] = tracked
	}
	o.event(event)
}
