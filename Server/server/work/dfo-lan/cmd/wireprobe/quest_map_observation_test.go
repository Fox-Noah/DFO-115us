package main

import (
	"dfolan/internal/game/protocol"
	"dfolan/internal/game/wire"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type failSecondFrameConnection struct {
	recordingConnection
	writes int
}

func (c *failSecondFrameConnection) Write(p []byte) (int, error) {
	c.writes++
	if c.writes == 2 {
		return 0, errors.New("second frame not written")
	}
	return c.Buffer.Write(p)
}

func TestQuestMapObservationTracksOnlySuccessfullyWrittenState(t *testing.T) {
	conn := &failSecondFrameConnection{}
	var observed []map[string]any
	output := newConnectionOutput(conn, make([]byte, wire.SessionKeyBytes), "owned-scene", func(e map[string]any) { observed = append(observed, e) })
	done, err := protocol.CompletedQuests([]uint32{3145, 3155, 3194})
	require.NoError(t, err)
	plan, err := preparePackets(output.keys, []outboundPacket{
		{"experience", 0, 37, []byte{15}},
		{"completed", 0, 342, done},
	})
	require.NoError(t, err)
	var callbacks []uint16
	require.Error(t, output.writePrepared(plan, func(p preparedPacket) { callbacks = append(callbacks, p.ID) }))
	require.Len(t, observed, 1, "failed completed-list write must not appear as delivered state")
	require.Equal(t, byte(15), observed[0]["level"])
	require.Equal(t, []uint16{37}, callbacks)
	require.Equal(t, plan[0].Raw, conn.Bytes(), "observation must preserve the original frame")
}

func TestQuestMapObservationCoversSingleAndEntryBatchWrites(t *testing.T) {
	conn := &recordingConnection{}
	var observed []map[string]any
	output := newConnectionOutput(conn, make([]byte, wire.SessionKeyBytes), "owned-scene", func(e map[string]any) { observed = append(observed, e) })
	done, err := protocol.CompletedQuests([]uint32{3145, 3155, 3194, 3195})
	require.NoError(t, err)
	require.NoError(t, output.send(0, 342, done))
	require.Len(t, observed, 1)
	require.Equal(t, uint32(4), observed[0]["completed_count"])
	require.Equal(t, true, observed[0]["count_matches_body"])
	require.Equal(t, false, observed[0]["frame_compressed"])
	bits := observed[0]["completed_gates"].(map[string]bool)
	require.True(t, bits["3194"])
	require.True(t, bits["3195"])
	require.False(t, bits["3196"])
	require.False(t, bits["3279"])
	plan, err := preparePackets(output.keys, []outboundPacket{{"actor_appearance_ready", 0, 2, []byte{0}}, {"completed_quests_restored", 0, 342, done}})
	require.NoError(t, err)
	require.NoError(t, output.writePrepared(plan, nil))
	require.Len(t, observed, 3)
	require.Equal(t, "actor_appearance_ready", observed[1]["phase"])
	require.Equal(t, "completed_quests_restored", observed[2]["phase"])
}
