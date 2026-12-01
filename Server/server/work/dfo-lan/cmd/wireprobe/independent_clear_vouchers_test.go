package main

import (
	"bytes"
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/database"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/legion"
	"dfolan/internal/loot"
	"dfolan/internal/workflow"
	"encoding/binary"
	"encoding/json"
	"testing"
)

const independentClearVoucherID = 199991050

func addIndependentClearVoucher(w *worldSession) {
	if w.loot.Catalog.Rules == nil {
		w.loot.Catalog.Rules = map[string]catalog.ScriptRecord{}
	}
	w.loot.Catalog.Rules["etc/itemdropinfo_clearreward.etc"] = catalog.ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[local clear voucher rewards]"}, {Type: 0, Value: independentClearVoucherID}, {Type: 0, Value: 1}}}
	w.loot.Catalog.Items[independentClearVoucherID] = catalog.LootItem{ID: independentClearVoucherID, Kind: "stackable", StackableType: "[booster]", StackLimit: 10000, Script: catalog.ScriptRecord{Cells: []pvf.Token{{Type: 3, Text: "[auto use on drop]"}, {Type: 3, Text: "[local cera voucher]"}, {Type: 0, Value: 50}}}}
	if w.loot.BagRules.Slots == nil {
		w.loot.BagRules.Slots = map[string][2]uint16{}
	}
}

func independentClearBagCount(t *testing.T, w *worldSession, template uint32) uint32 {
	t.Helper()
	bag, err := inventory.ReadBag(w.role.State)
	if err != nil {
		t.Fatal(err)
	}
	var amount uint32
	for _, item := range bag.Items {
		if item.Template == template {
			amount += item.Amount
		}
	}
	return amount
}

func independentClearBalance(t *testing.T, w *worldSession) uint64 {
	t.Helper()
	balance, err := w.store.AccountCera(context.Background(), w.role.AccountID)
	if err != nil {
		t.Fatal(err)
	}
	return balance
}

func requireIndependentClearBalance(t *testing.T, w *worldSession, want uint64) {
	t.Helper()
	if got := independentClearBalance(t, w); got != want {
		t.Fatalf("Cera balance = %d, want %d", got, want)
	}
}

func requireIndependentClearBalancePacket(t *testing.T, packets []outboundPacket, balance uint64) {
	t.Helper()
	want, err := protocol.CeraBalance(balance)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range packets {
		if p.ID == 53 {
			if p.Kind != 0 || !bytes.Equal(p.Payload, want) {
				t.Fatalf("NOTI53 balance payload = % x, want % x", p.Payload, want)
			}
			return
		}
	}
	t.Fatal("no current Cera balance notification")
}

func setIndependentClearBag(t *testing.T, w *worldSession, key string, items []inventory.BagItem) {
	t.Helper()
	role, _, err := w.store.CommitCharacterEvent(context.Background(), w.account, w.role.ID, w.role.ConfigVersion, key, "test-fixture", func(current database.Character) (json.RawMessage, json.RawMessage, error) {
		bag, err := inventory.ReadBag(current.State)
		if err != nil {
			return nil, nil, err
		}
		bag.Items = items
		next, err := inventory.SaveBag(current.State, bag)
		return next, json.RawMessage(`{}`), err
	})
	if err != nil {
		t.Fatal(err)
	}
	role.WireID = w.role.WireID
	w.role = role
}

func requireIndependentVoucherBasicRow(t *testing.T, packets []outboundPacket, offset int) {
	t.Helper()
	for _, p := range packets {
		if p.ID == legion.NotiClearRewardBasic {
			if len(p.Payload) != 7772 || binary.LittleEndian.Uint32(p.Payload[offset:]) != independentClearVoucherID || binary.LittleEndian.Uint32(p.Payload[offset+4:]) != 1 {
				t.Fatalf("N2252 voucher row differs from grant at %d", offset)
			}
			return
		}
	}
	t.Fatal("no native basic reward packet")
}

func TestIndependentNativeLegionVoucherWireAndDurableGrant(t *testing.T) {
	for _, name := range []string{"Dimension Cloister", "DuskyIsland"} {
		t.Run(name, func(t *testing.T) {
			w := nativeSettlementWorld(t, name)
			addIndependentClearVoucher(w)
			balance := independentClearBalance(t, w)
			w.loot.BagRules.Slots["[booster]"] = [2]uint16{80, 80}
			nativeTestBattle(t, w, "voucher-attempt", true)
			packets, err := w.completeNativeLegionStage()
			if err != nil || independentClearBagCount(t, w, independentClearVoucherID) != 0 || independentClearBagCount(t, w, 21) != 8 || independentClearBagCount(t, w, 22) != 3 {
				t.Fatal("source rows or fixed voucher not committed", err)
			}
			requireIndependentVoucherBasicRow(t, packets, 1644)
			requireIndependentClearBalance(t, w, balance+50)
			requireIndependentClearBalancePacket(t, packets, balance+50)
			before := append([]byte(nil), w.role.State...)
			if _, err := w.completeNativeLegionStage(); err != nil || !bytes.Equal(before, w.role.State) {
				t.Fatal("native retry paid twice", err)
			}
			requireIndependentClearBalance(t, w, balance+50)
		})
	}
}

func TestIndependentVenusVoucherWireAndDurableGrant(t *testing.T) {
	w := venusSourceRewardFixture(t)
	addIndependentClearVoucher(w)
	balance := independentClearBalance(t, w)
	w.loot.BagRules.Slots["[booster]"] = [2]uint16{80, 80}
	packets, err := w.completeVenusStage()
	if err != nil || independentClearBagCount(t, w, independentClearVoucherID) != 0 || independentClearBagCount(t, w, 21) != 8 || independentClearBagCount(t, w, 22) != 3 {
		t.Fatal("source rows or fixed voucher not committed", err)
	}
	requireIndependentVoucherBasicRow(t, packets, 1644)
	requireIndependentClearBalance(t, w, balance+50)
	requireIndependentClearBalancePacket(t, packets, balance+50)
	before := append([]byte(nil), w.role.State...)
	if _, err := w.completeVenusStage(); err != nil || !bytes.Equal(before, w.role.State) {
		t.Fatal("Venus retry paid twice", err)
	}
	requireIndependentClearBalance(t, w, balance+50)
}

func TestIndependentIspinsVoucherWireAndDurableGrant(t *testing.T) {
	w := ispinsSQLiteRewardWorld(t)
	addIndependentClearVoucher(w)
	balance := independentClearBalance(t, w)
	w.loot.BagRules.Slots["[booster]"] = [2]uint16{80, 80}
	packets, err := w.completeIspinsStage()
	if err != nil || independentClearBagCount(t, w, independentClearVoucherID) != 0 || independentClearBagCount(t, w, 21) != 8 || independentClearBagCount(t, w, 22) != 3 {
		t.Fatal("source rows or fixed voucher not committed", err)
	}
	requireIndependentVoucherBasicRow(t, packets, 1644)
	requireIndependentClearBalance(t, w, balance+50)
	requireIndependentClearBalancePacket(t, packets, balance+50)
	before := append([]byte(nil), w.role.State...)
	if _, err := w.completeIspinsStage(); err != nil || !bytes.Equal(before, w.role.State) {
		t.Fatal("Ispins retry paid twice", err)
	}
	requireIndependentClearBalance(t, w, balance+50)
}

func TestIndependentForestVoucherWireAndDurableGrant(t *testing.T) {
	for _, hard := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal-stage", true: "extreme-final"}[hard], func(t *testing.T) {
			w := ispinsSQLiteRewardWorld(t)
			w.ispins = nil
			w.forest = &forestRun{hard: hard}
			stage := 0
			id := legion.ForestStageDungeons[stage]
			rows := legion.ForestNormalStageRewards()
			offset := 0
			if hard {
				stage, id = 2, legion.ForestHardStageDungeons[2]
				rows = append(legion.ForestHardFinalBasic(), legion.ForestHardFinalAdditional()...)
				offset = 1600 + 44*len(legion.ForestHardFinalBasic())
			}
			for _, row := range rows {
				w.loot.Catalog.Items[row.Template] = catalog.LootItem{ID: row.Template, Kind: "stackable", StackableType: "[etc]", StackLimit: 10000}
			}
			w.loot.BagRules.Slots["[etc]"] = [2]uint16{68, 79}
			w.loot.BagRules.Slots["[booster]"] = [2]uint16{80, 80}
			addIndependentClearVoucher(w)
			balance := independentClearBalance(t, w)
			w.activeDungeon = &dungeon.Session{Definition: catalog.DungeonDefinition{ID: id}, RunID: "forest-voucher"}
			w.activeDungeon.MarkSceneCompleted()
			packets, err := w.completeForestStage()
			if err != nil || independentClearBagCount(t, w, independentClearVoucherID) != 0 {
				t.Fatal("forest voucher not committed", err)
			}
			for _, row := range rows {
				if independentClearBagCount(t, w, row.Template) < row.Amount {
					t.Fatal("forest original authored row lost", row)
				}
			}
			requireIndependentVoucherBasicRow(t, packets, offset)
			requireIndependentClearBalance(t, w, balance+50)
			requireIndependentClearBalancePacket(t, packets, balance+50)
			before := append([]byte(nil), w.role.State...)
			if _, err := w.completeForestStage(); err != nil || !bytes.Equal(before, w.role.State) {
				t.Fatal("forest retry paid twice", err)
			}
			requireIndependentClearBalance(t, w, balance+50)
		})
	}
}

func TestIndependentApocalypseVoucherWireMatchesPaidCard(t *testing.T) {
	w := apocalypseRewardSession(t, 0, 6)
	prepareApocalypseRewardFixture(t, w)
	addIndependentClearVoucher(w)
	balance := independentClearBalance(t, w)
	grant, err := w.apocalypseTerminalReward(legion.CmdRewardEnd, "voucher")
	if err != nil || independentClearBagCount(t, w, independentClearVoucherID) != 0 || w.cardPlan == nil || w.cardPlan.Voucher != (loot.Award{Template: independentClearVoucherID, Amount: 1}) {
		t.Fatal("paid card missing frozen voucher", err)
	}
	requireIndependentVoucherBasicRow(t, grant.Plan, 1600+44*(len(grant.Granted)-2))
	requireIndependentClearBalance(t, w, balance+50)
	requireIndependentClearBalancePacket(t, grant.Plan, balance+50)
	before := append([]byte(nil), w.role.State...)
	// Reopening the durable run after an interrupted presentation reuses the
	// whole original grant; acknowledging a card never pays that list again.
	w.apocalypse.Rewarded = false
	if _, err := w.apocalypseTerminalReward(legion.CmdRewardEnd, "replay"); err != nil || !bytes.Equal(before, w.role.State) {
		t.Fatal("terminal retry paid twice", err)
	}
	requireIndependentClearBalance(t, w, balance+50)
	for _, index := range []byte{0, 3} {
		packets, err := w.grantFreeCard(index)
		if err != nil || !bytes.Equal(before, w.role.State) {
			t.Fatal("card acknowledgement paid voucher twice", err)
		}
		requireIndependentClearBalance(t, w, balance+50)
		requireIndependentClearBalancePacket(t, packets, balance+50)
	}
}

func TestIndependentForestAutomaticVoucherFullBagAndRetry(t *testing.T) {
	for _, materialFull := range []bool{false, true} {
		t.Run(map[bool]string{false: "full-voucher-page", true: "full-material-page"}[materialFull], func(t *testing.T) {
			w := ispinsSQLiteRewardWorld(t)
			w.ispins, w.forest = nil, &forestRun{}
			for _, row := range legion.ForestNormalStageRewards() {
				w.loot.Catalog.Items[row.Template] = catalog.LootItem{ID: row.Template, Kind: "stackable", StackableType: "[etc]", StackLimit: 10000}
			}
			w.loot.BagRules.Slots["[etc]"], w.loot.BagRules.Slots["[booster]"] = [2]uint16{68, 79}, [2]uint16{80, 80}
			addIndependentClearVoucher(w)
			balance := independentClearBalance(t, w)
			w.activeDungeon = &dungeon.Session{Definition: catalog.DungeonDefinition{ID: legion.ForestStageDungeons[0]}, RunID: "forest-full-bag"}
			w.activeDungeon.MarkSceneCompleted()
			items := []inventory.BagItem{{Slot: 80, Template: independentClearVoucherID, Amount: 10000}}
			if materialFull {
				for slot := uint16(68); slot <= 79; slot++ {
					items = append(items, inventory.BagItem{Slot: slot, Template: 21, Amount: 100})
				}
			}
			setIndependentClearBag(t, w, "fixture-fill-pages", items)
			packets, err := w.completeForestStage()
			if materialFull {
				if err == nil || len(packets) != 0 || w.forest.cleared[0] {
					t.Fatal("failed material grant was published or marked paid", packets, err)
				}
				requireIndependentClearBalance(t, w, balance)
				if independentClearBagCount(t, w, independentClearVoucherID) != 10000 {
					t.Fatal("failed material grant changed existing vouchers")
				}
				for _, row := range legion.ForestNormalStageRewards() {
					if independentClearBagCount(t, w, row.Template) != 0 {
						t.Fatal("failed material grant leaked an authored reward", row)
					}
				}
				setIndependentClearBag(t, w, "fixture-free-material-page", items[:1])
				packets, err = w.completeForestStage()
			}
			if err != nil || !w.forest.cleared[0] || independentClearBagCount(t, w, independentClearVoucherID) != 10000 {
				t.Fatal("automatic voucher could not settle without an inventory slot", err)
			}
			for _, row := range legion.ForestNormalStageRewards() {
				if independentClearBagCount(t, w, row.Template) != row.Amount {
					t.Fatal("forest authored reward missing or duplicated", row)
				}
			}
			requireIndependentVoucherBasicRow(t, packets, 0)
			requireIndependentClearBalance(t, w, balance+50)
			requireIndependentClearBalancePacket(t, packets, balance+50)
			before := append([]byte(nil), w.role.State...)
			if _, err := w.completeForestStage(); err != nil || !bytes.Equal(before, w.role.State) {
				t.Fatal("forest retry paid twice after freeing the material page", err)
			}
			requireIndependentClearBalance(t, w, balance+50)
		})
	}
}

func TestIndependentBakalNativeListKeepsMaterialAndVoucher(t *testing.T) {
	c, now := bakalNativeClient(t)
	w := c.worldState
	w.loot = &loot.Service{Catalog: catalog.LootCatalog{Items: map[uint32]catalog.LootItem{17: {ID: 17, Kind: "stackable"}, independentClearVoucherID: {ID: independentClearVoucherID, Kind: "stackable"}}}}
	p := workflow.BakalRewardPlan{Eligible: true, Cards: map[string][]loot.Award{"squad_item": {{Template: 17, Amount: 8}}, "party_card": {{Template: 17, Amount: 3}, {Template: independentClearVoucherID, Amount: 1}}}}
	ui, err := w.prepareBakalRewardUI(p, now)
	if err != nil || ui == nil {
		t.Fatal(err)
	}
	var expected []byte
	for _, f := range ui.packets {
		if f.ID == 587 && f.Payload[0] == 3 {
			expected, err = protocol.BakalRewardList115(3, []protocol.BakalRewardActor{{Actor: w.role.WireID, Name: w.role.Name, CardIndex: -1, Materials: []protocol.BakalRewardMaterial{{Template: 17, Amount: 3}, {Template: independentClearVoucherID, Amount: 1}}}})
			if err != nil || !bytes.Equal(expected, f.Payload) {
				t.Fatal("Bakal list omitted or replaced a frozen row", err)
			}
		}
	}
	if expected == nil {
		t.Fatal("Bakal party reward list missing")
	}
}
