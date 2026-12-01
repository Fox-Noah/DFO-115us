package workflow

import (
	"context"
	"crypto/rand"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"fmt"
)

type EquipmentQualityReceipt struct {
	Request   protocol.EquipmentQualityRequest `json:"request"`
	Box       uint32                           `json:"box"`
	Remaining uint32                           `json:"remaining"`
	Record    []byte                           `json:"record"`
}

func (s *ItemService) ChangeEquipmentQuality(ctx context.Context, role database.Character, equipment *inventory.EquipmentCatalog, r protocol.EquipmentQualityRequest) (database.Character, EquipmentQualityReceipt, error) {
	var out EquipmentQualityReceipt
	before, err := inventory.ReadBag(role.State)
	if err != nil {
		return role, out, err
	}
	key := fmt.Sprintf("equipment-quality:%d:%d:%d:%d", before.EquipmentQualitySeq, r.Space, r.Slot, r.BoxSlot)
	saved, _, err := s.Store.CommitCharacterEvent(ctx, role.AccountID, role.ID, role.ConfigVersion, key, "equipment-quality-v1", func(current database.Character) (json.RawMessage, json.RawMessage, error) {
		bag, e := inventory.ReadBag(current.State)
		if e != nil {
			return nil, nil, e
		}
		if bag.EquipmentQualitySeq != before.EquipmentQualitySeq || bag.EquipmentQualitySeq == ^uint64(0) {
			return nil, nil, fmt.Errorf("stale equipment quality sequence")
		}
		var box uint32
		for _, item := range bag.Items {
			if item.Slot == r.BoxSlot && item.Amount > 0 {
				box = item.Template
				break
			}
		}
		if box != 15 && box != 10404648 {
			return nil, nil, fmt.Errorf("slot is not an owned equipment quality box")
		}
		if equipment == nil {
			return nil, nil, fmt.Errorf("equipment catalog unavailable")
		}
		rows := bag.Equipment
		if r.Space == 3 {
			rows = bag.Worn
		}
		index := -1
		for i, item := range rows {
			if item.Slot == r.Slot && item.Template == r.Template {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, nil, fmt.Errorf("equipment quality target is not owned")
		}
		def, e := equipment.Definition(r.Template)
		if e != nil {
			return nil, nil, e
		}
		kind := def.Fields["[equipment type]"]
		if len(kind) == 0 || kind[0].Type != 6 || kind[0].Text == "[creature]" || kind[0].Text == "[avatar]" || (r.Space == 3 && (r.Slot < 12 || r.Slot > 25)) {
			return nil, nil, fmt.Errorf("unsupported quality target type")
		}
		if box == 10404648 && (kind[0].Text == "[title name]" || kind[0].Text == "[title]") {
			return nil, nil, fmt.Errorf("gold quality box cannot adjust titles")
		}
		row := inventory.EquipmentRow(rows[index])
		var seed [4]byte
		if _, e = rand.Read(seed[:]); e != nil {
			return nil, nil, e
		}
		value := binary.LittleEndian.Uint32(seed[:])
		// Native147574AC0/147571410 recognize this explicit100-percent seed.
		if box == 10404648 {
			value = 999999998
		}
		binary.LittleEndian.PutUint32(row[6:10], value)
		rows = append([]inventory.BagEquipment(nil), rows...)
		rows[index].Record = append([]byte(nil), row[:]...)
		if r.Space == 3 {
			bag.Worn = rows
		} else {
			bag.Equipment = rows
		}
		var remaining uint32
		bag, remaining, e = bag.Consume(s.Items.Catalog, r.BoxSlot, box)
		if e != nil {
			return nil, nil, e
		}
		bag.EquipmentQualitySeq++
		state, e := inventory.SaveBag(current.State, bag)
		if e != nil {
			return nil, nil, e
		}
		out = EquipmentQualityReceipt{r, box, remaining, append([]byte(nil), row[:]...)}
		receipt, e := json.Marshal(out)
		return state, receipt, e
	})
	if err != nil {
		return role, out, err
	}
	receipt, err := s.Store.CharacterEventReceipt(ctx, role.AccountID, role.ID, key)
	if err == nil {
		err = json.Unmarshal(receipt, &out)
	}
	if err != nil {
		return role, out, err
	}
	if out.Request != r || len(out.Record) != protocol.CurrentItemRecordSize {
		return role, out, fmt.Errorf("equipment quality receipt conflict")
	}
	saved.WireID = role.WireID
	return saved, out, nil
}
