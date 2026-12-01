package quest

import "dfolan/internal/game/protocol"

// FinishKindFlag maps the PVF [type] onto the completion flag the CMD34 reply
// carries. Values 0 and 25 additionally make the client read a consumed-item
// list before the sub-operation byte, and 8 selects a third layout, so the
// flag must stay consistent with the emitted sections. The pinned values come
// from the gf115 20261006-165615 capture paired against each quest's PVF
// [type]; every other kind falls back to 3 ([clear map]), which shares the
// generic layout with all non-special flags.
func FinishKindFlag(kind string) byte {
	switch kind {
	case "[seeking]":
		return 0
	case "[clear map]":
		return 3
	case "[meet npc]":
		return 4
	case "[custom quest]":
		return 19
	case "[seek n meet npc]":
		return 25
	case "[reach the range]":
		return 64
	case "[look cinematic]", "[arrive in town]":
		return 65
	default:
		return 3
	}
}

// FinishRewardRows renders the inline CMD34 reward rows from the committed
// receipt: the wallet row first when gold was paid (slot 0 / template 0, as
// captured), then each granted item in award order. Stackables carry their
// amount in the data field; equipment carries the observed marker because the
// client forces the displayed count to 1 and reads its real attributes from
// the following NOTI13 snapshot.
func (s *Service) FinishRewardRows(r FinishReceipt) []protocol.QuestFinishedReward {
	var rows []protocol.QuestFinishedReward
	if r.Gold > 0 {
		rows = append(rows, protocol.QuestFinishedReward{Data: r.Gold})
	}
	for _, item := range r.Items {
		if s.Inventory != nil && s.Inventory.Catalog.Items[item.Template].Kind == "stackable" {
			var slot uint16
			if len(item.Slots) > 0 {
				slot = item.Slots[0]
			}
			rows = append(rows, protocol.QuestFinishedReward{Slot: slot, Template: item.Template, Data: item.Amount})
			continue
		}
		for _, slot := range item.Slots {
			rows = append(rows, protocol.QuestFinishedReward{Slot: slot, Template: item.Template, Data: protocol.QuestFinishedEquipmentData})
		}
	}
	return rows
}

// FinishConsumeRows renders the CMD34 consumed list from the ordinary-bag
// slots the objective settlement drained.
func FinishConsumeRows(r FinishReceipt) []protocol.QuestFinishedConsume {
	rows := make([]protocol.QuestFinishedConsume, 0, len(r.ConsumedRows))
	for _, c := range r.ConsumedRows {
		rows = append(rows, protocol.QuestFinishedConsume{Slot: c.Slot, Count: c.Amount})
	}
	return rows
}
