package protocol

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

// Quest 3146 of gf115 20261006-165615: flag 3 [clear map], exp 6566, gold 216
// then the three accessory rewards. The official body appends ~10 unread tail
// bytes which are not part of the client contract and are not emitted.
func TestLocalQuestFinishedCapturedRewardRows(t *testing.T) {
	p, e := QuestFinished(3146, 3, 6566, nil, []QuestFinishedReward{
		{Slot: 0, Template: 0, Data: 216},
		{Slot: 17, Template: 20002, Data: QuestFinishedEquipmentData},
		{Slot: 18, Template: 24002, Data: QuestFinishedEquipmentData},
		{Slot: 19, Template: 22002, Data: QuestFinishedEquipmentData},
	})
	want := "014a0c03a61900000004000000000000d80000000000000000000000001100224e0000bab400000000000000000000001200c25d0000bab400000000000000000000001300f2550000bab40000000000000000000000"
	if e != nil || hex.EncodeToString(p) != want {
		t.Fatal("quest 3146 captured body mismatch", e, hex.EncodeToString(p))
	}
}

// Quest 11019 [seeking] (flag 0): one consumed bag slot precedes the reward
// list; three stackables carry their amounts and the equipment row the marker.
func TestLocalQuestFinishedCapturedSeekingConsume(t *testing.T) {
	p, e := QuestFinished(11019, 0, 0, []QuestFinishedConsume{{Slot: 233, Count: 1}}, []QuestFinishedReward{
		{Slot: 233, Template: 3227, Data: 5},
		{Slot: 123, Template: 3166, Data: 20},
		{Slot: 234, Template: 3619, Data: 1},
		{Slot: 10, Template: 18400, Data: QuestFinishedEquipmentData},
	})
	want := "010b2b00000000000100e900010000000004e9009b0c0000050000000000000000000000007b005e0c000014000000000000000000000000ea00230e0000010000000000000000000000000a00e0470000bab40000000000000000000000"
	if e != nil || hex.EncodeToString(p) != want {
		t.Fatal("quest 11019 captured body mismatch", e, hex.EncodeToString(p))
	}
}

func TestLocalCompletedQuestsNativeBitmap(t *testing.T) {
	b, e := os.ReadFile("testdata/native_completed_quests.json")
	if e != nil {
		t.Fatal(e)
	}
	var f struct {
		Payload   string `json:"payload_hex"`
		Consumed  int
		IDs       []uint32 `json:"completed_ids"`
		Truncated string   `json:"truncation_failure"`
	}
	if e = json.Unmarshal(b, &f); e != nil {
		t.Fatal(e)
	}
	p, e := CompletedQuests(f.IDs)
	if e != nil || hex.EncodeToString(p) != f.Payload || len(p) != f.Consumed || f.Truncated == "" {
		t.Fatal("current completion bitmap mismatch", e)
	}
}
