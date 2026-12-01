package inventory

import (
	"bytes"
	"dfolan/internal/catalog"
	"encoding/binary"
	"encoding/json"
	"testing"
)

func TestSoulUnificationMergesSavedBalancesAndAliases(t *testing.T) {
	raw := json.RawMessage(`{"version":"account-materials-v1","counts":{"371":7,"375":11,"372":3,"376":5,"373":13,"377":17,"374":19,"378":23,"379":29,"0":31,"1":37,"367":41}}`)
	m, err := ReadAccountMaterials(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct {
		retired, retained, count uint32
		slot                     uint16
	}{
		{10361512, 10099773, 18, 371}, {10361513, 10099774, 8, 372},
		{10361514, 10099775, 30, 373}, {10361515, 10158124, 42, 374},
	} {
		if m.Count(pair.retired) != pair.count || m.Count(pair.retained) != pair.count {
			t.Fatal("split soul balance", pair, m)
		}
		m, slot, err := m.Spend(pair.retired, 2)
		if err != nil || slot != pair.slot || m.Count(pair.retained) != pair.count-2 {
			t.Fatal("retired cost does not spend retained balance", pair, m, err)
		}
		m, slot, err = m.Add(pair.retired, 4)
		if err != nil || slot != pair.slot || m.Count(pair.retained) != pair.count+2 {
			t.Fatal("retired award does not credit retained balance", pair, m, err)
		}
	}
	if m.Count(10361516) != 29 || m.Count(10415190) != 31 || m.Count(10415191) != 37 || m.Count(3037) != 41 {
		t.Fatal("unrelated balances changed", m)
	}
	for _, row := range m.Rows() {
		id := binary.LittleEndian.Uint32(row[2:])
		if CanonicalMaterialTemplate(id) != id {
			t.Fatal("retired template emitted", id)
		}
	}
	saved, _ := m.Save()
	again, err := ReadAccountMaterials(saved)
	if err != nil {
		t.Fatal(err)
	}
	savedAgain, _ := again.Save()
	if !bytes.Equal(saved, savedAgain) {
		t.Fatal("migration double applied")
	}
	if _, err := ReadAccountMaterials(json.RawMessage(`{"version":"account-materials-v1","counts":{"371":4294967295,"375":1}}`)); err == nil {
		t.Fatal("overflow silently loses stock")
	}
}

func TestSoulUnificationLegacyContainersAndAcquisition(t *testing.T) {
	state := json.RawMessage(`{"keep":"yes","inventory":{"version":"ordinary-bag-v1","items":[{"slot":121,"Template":10361513,"Amount":7},{"slot":122,"Template":10099774,"Amount":3}]}}`)
	next, counts, err := MigrateAccountMaterialState(state, nil)
	if err != nil {
		t.Fatal(err)
	}
	bag, _ := ReadBag(next)
	m, _ := ReadAccountMaterials(counts)
	if len(bag.Items) != 0 || m.Count(10099774) != 10 || !bytes.Contains(next, []byte(`"keep":"yes"`)) {
		t.Fatal(string(next), m)
	}

	v, err := ReadExtendedVault(VaultState{Slots: 8, Items: json.RawMessage(`[{"slot":2,"template":10361515,"amount":4,"expire_time":123}]`)})
	if err != nil || v.Items[0].Template != 10158124 || v.Items[0].Amount != 4 || v.Items[0].ExpireTime != 123 {
		t.Fatal(v, err)
	}
	stored, err := SaveVault(v)
	if err != nil || bytes.Contains(stored, []byte("10361515")) {
		t.Fatal(string(stored), err)
	}

	c := catalog.LootCatalog{Items: map[uint32]catalog.LootItem{10099774: {ID: 10099774, Kind: "stackable", StackableType: "[material]", StackLimit: 999}}}
	rules := BagRules{Slots: map[string][2]uint16{"[material]": {121, 176}}, MissingStackLimit: 999}
	mail := MailItem{Stack: &BagItem{Template: 10361513, Amount: 5, ExpireTime: 123}}
	row, err := mail.Row()
	if err != nil || binary.LittleEndian.Uint32(row[2:]) != 10099774 {
		t.Fatal(row, err)
	}
	b, err := (Bag{Version: "ordinary-bag-v1"}).AddMailItem(c, rules, nil, mail)
	if err != nil || len(b.Items) != 1 || b.Items[0].Template != 10099774 || b.Items[0].Amount != 5 || b.Items[0].ExpireTime != 123 {
		t.Fatal(b, err)
	}
	b, _, err = b.Add(c, rules, 10361513, 2, 123)
	if err != nil || len(b.Items) != 1 || b.Items[0].Amount != 7 {
		t.Fatal(b, err)
	}
}

func TestSoulUnificationMixedCostsAndHistoricalBoxReceipt(t *testing.T) {
	// Equal old/new grade costs and refunds have zero net cost even at zero balance.
	m, err := settleEquipmentTransformSouls(NewAccountMaterials(), []MaterialCost{{Template: 10361515, Count: 1}}, []MaterialCost{{Template: 10158124, Count: 1}})
	if err != nil || m.Count(10158124) != 0 {
		t.Fatal(m, err)
	}
	m, _, _ = m.Add(10158124, 7)
	costs := []MaterialCost{{Template: 10361515, Count: 3}, {Template: 10158124, Count: 5}}
	if _, _, err := PayMaterialsWithStore(Bag{}, m, costs, 1); err == nil {
		t.Fatal("split aliases undercharged cost")
	}
	b := Bag{Version: "ordinary-bag-v1", Items: []BagItem{{Slot: 121, Template: 10361515, Amount: 2}}}
	b, m, err = PayMaterialsWithStore(b, m, costs, 1)
	if err != nil || len(b.Items) != 0 || m.Count(10158124) != 1 {
		t.Fatal(b, m, err)
	}

	slots := [2]uint16{121, 176}
	s := ItemService{Boxes: &BoxCatalog{Rewards: map[string]BoxReward{"10361513": {StackableType: "[material]", StackLimit: 999, Slots: &slots}}}}
	grant := ConsumeGrant{Template: 10361513, Count: 3}
	b, _, err = s.grantBoxPrize(Bag{Version: "ordinary-bag-v1"}, grant, func(uint32) (PremiumActivation, bool) { return PremiumActivation{}, false })
	if err != nil || len(b.Items) != 1 || b.Items[0].Template != 10099774 || b.Items[0].Amount != 3 {
		t.Fatal(b, err)
	}
	grants := []ConsumeGrant{grant, {Template: 10099774, Count: 2}}
	rows := BoxMainResultRows(grants)
	if len(rows) != 2 || rows[0].Template != 10099774 || rows[1].Template != 10099774 {
		t.Fatal(rows)
	}
	entries := BoxNoticeEntries(BoxTable{}, nil, grants)
	if len(entries) != 1 || entries[0].Key != 10099774 || entries[0].Value != 5 {
		t.Fatal(entries)
	}
}
