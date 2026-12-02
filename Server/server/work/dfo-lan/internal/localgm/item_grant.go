package localgm

import (
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

type ItemGrant struct {
	Template  uint32                 `json:"template,omitempty"`
	Amount    uint32                 `json:"amount,omitempty"`
	Equipment *inventory.GMEquipment `json:"equipment,omitempty"`
	Mail      bool                   `json:"mail,omitempty"`
	Message   string                 `json:"message,omitempty"`
}

func GrantItem(a *inventory.Awarder, state json.RawMessage, r ItemGrant) (json.RawMessage, []database.MailAsset, error) {
	fail := func(err error) (json.RawMessage, []database.MailAsset, error) { return nil, nil, err }
	if r.Template < 2 || r.Amount == 0 {
		return fail(fmt.Errorf("需要真实物品和数量"))
	}
	if a == nil {
		return fail(fmt.Errorf("物品来源未准备"))
	}
	entry := a.Catalog.Items[r.Template]
	original := state
	if r.Mail {
		state = json.RawMessage(`{"inventory":{"version":"ordinary-bag-v1","items":[],"equipment":[]}}`)
	}
	assets := []database.MailAsset{}
	if entry.Kind == "stackable" {
		if r.Equipment != nil {
			return fail(fmt.Errorf("堆叠物品不能附带装备打造参数"))
		}
		if r.Mail {
			def, ok := a.Catalog.Items[r.Template]
			if !ok {
				return fail(fmt.Errorf("物品定义缺失"))
			}
			limit := def.StackLimit
			if limit == 0 {
				limit = a.Rules.MissingStackLimit
			}
			if r.Amount > limit {
				return fail(fmt.Errorf("邮件数量超过堆叠上限%d", limit))
			}
			it := inventory.BagItem{Template: r.Template, Amount: r.Amount, ExpireTime: inventory.GrantExpireTime}
			m := inventory.MailItem{Stack: &it}
			if _, err := m.Row(); err != nil {
				return fail(err)
			}
			raw, _ := json.Marshal(m)
			return original, []database.MailAsset{{Item: raw}}, nil
		}
		updated, _, err := a.Grant(state, r.Template, r.Amount)
		if err == nil {
			updated, err = preserveGMStackFields(state, updated)
		}
		return updated, nil, err
	}
	if r.Amount > 9 {
		return fail(fmt.Errorf("装备每批最多9件"))
	}
	if a.Equipment == nil {
		return fail(fmt.Errorf("装备来源未准备"))
	}
	kind, err := a.Equipment.EquipmentKind(r.Template)
	if err != nil {
		return fail(err)
	}
	avatar := inventory.EquipmentBagSpace(kind) == 1
	if avatar {
		if r.Equipment != nil {
			return fail(fmt.Errorf("时装不能使用普通装备打造参数"))
		}
		// Avatar shop delivery already stores template+period in list 1. Reuse the
		// same mail claim placement instead of inventing a list-0 equipment row.
		for n := uint32(0); n < r.Amount; n++ {
			item := inventory.MailItem{Space: 1, Equipment: &inventory.BagEquipment{Template: r.Template, Period: inventory.GrantExpireTime}}
			if _, err = item.Row(); err != nil {
				return fail(err)
			}
			if r.Mail {
				raw, _ := json.Marshal(item)
				assets = append(assets, database.MailAsset{Item: raw})
			} else {
				b, e := inventory.ReadBag(state)
				if e != nil {
					return fail(e)
				}
				b, e = b.AddMailItem(a.Catalog, a.Rules, a.Equipment, item)
				if e != nil {
					return fail(e)
				}
				state, e = inventory.SaveBag(state, b)
				if e != nil {
					return fail(e)
				}
			}
		}
	} else {
		updated, receipt, e := a.Grant(state, r.Template, r.Amount)
		if e != nil {
			return fail(e)
		}
		b, e := inventory.ReadBag(updated)
		if e != nil {
			return fail(e)
		}
		wanted := map[uint16]bool{}
		for _, slot := range receipt.Slots {
			wanted[slot] = true
		}
		rows := b.Equipment
		if inventory.IsPetGear(kind) {
			rows = b.Special[7]
		}
		for i, it := range rows {
			if !wanted[it.Slot] || it.Template != r.Template {
				continue
			}
			if r.Equipment != nil {
				it, e = inventory.EditGMEquipment(a.Equipment, it, *r.Equipment)
				if e != nil {
					return fail(e)
				}
				rows[i] = it
			}
			if r.Mail {
				m := inventory.MailItem{Equipment: &it}
				if _, e = m.Row(); e != nil {
					return fail(e)
				}
				raw, _ := json.Marshal(m)
				assets = append(assets, database.MailAsset{Item: raw})
			}
		}
		if inventory.IsPetGear(kind) {
			b.Special[7] = rows
		} else {
			b.Equipment = rows
		}
		state, e = inventory.SaveBag(updated, b)
		if e != nil {
			return fail(e)
		}
	}
	if r.Mail {
		return original, assets, nil
	}
	state, err = preserveGMStackFields(original, state)
	return state, nil, err
}

// Keep future stack-instance fields through the ordinary awarder's typed bag
// roundtrip. Identity is slot+template; metadata never follows a replaced item.
func preserveGMStackFields(before, after json.RawMessage) (json.RawMessage, error) {
	var oldDoc, newDoc map[string]json.RawMessage
	if err := json.Unmarshal(before, &oldDoc); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(after, &newDoc); err != nil {
		return nil, err
	}
	var oldInv, newInv map[string]json.RawMessage
	if raw := oldDoc["inventory"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &oldInv); err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal(newDoc["inventory"], &newInv); err != nil {
		return nil, err
	}
	known := map[string]bool{}
	typ := reflect.TypeOf(inventory.BagItem{})
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		key := strings.Split(f.Tag.Get("json"), ",")[0]
		if key == "" {
			key = f.Name
		}
		known[strings.ToLower(key)] = true
	}
	for _, key := range []string{"items", "pet_items"} {
		var oldRows, newRows []json.RawMessage
		if raw := oldInv[key]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &oldRows); err != nil {
				return nil, err
			}
		}
		if raw := newInv[key]; len(raw) > 0 {
			if err := json.Unmarshal(raw, &newRows); err != nil {
				return nil, err
			}
		}
		oldByID := map[[2]uint32]json.RawMessage{}
		for _, raw := range oldRows {
			var row inventory.BagItem
			if err := json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			oldByID[[2]uint32{uint32(row.Slot), row.Template}] = raw
		}
		for i, raw := range newRows {
			var row inventory.BagItem
			if err := json.Unmarshal(raw, &row); err != nil {
				return nil, err
			}
			old, ok := oldByID[[2]uint32{uint32(row.Slot), row.Template}]
			if !ok {
				continue
			}
			var previous, current map[string]json.RawMessage
			_ = json.Unmarshal(old, &previous)
			_ = json.Unmarshal(raw, &current)
			for k, v := range previous {
				if !known[strings.ToLower(k)] {
					current[k] = v
				}
			}
			var err error
			newRows[i], err = json.Marshal(current)
			if err != nil {
				return nil, err
			}
		}
		if len(newRows) > 0 {
			var err error
			newInv[key], err = json.Marshal(newRows)
			if err != nil {
				return nil, err
			}
		}
	}
	var err error
	newDoc["inventory"], err = json.Marshal(newInv)
	if err != nil {
		return nil, err
	}
	return json.Marshal(newDoc)
}
