package database

import (
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/inventory"
	"dfolan/internal/savecontract"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestOdysseyCurrentHonorSQLiteTemplateReplayAndRollback(t *testing.T) {
	for _, legacyTemplate := range []uint32{8300, 8200} {
		t.Run(fmt.Sprint(legacyTemplate), func(t *testing.T) {
			store, ctx := sqlcTestStore(t)
			account, err := store.DevelopmentAccount(ctx, "current-honor")
			if err != nil {
				t.Fatal(err)
			}
			req := append([]byte{0, 4, 0, 0, 0}, []byte("test")...)
			req = append(req, 0, 0, 0, 0, 0, 0, 255, 0, 1, 0, 2, 0)
			for len(req)%8 != 0 {
				req = append(req, 0)
			}
			role, err := store.CreateCharacter(ctx, Character{AccountID: account, Name: "CurrentHonor", Request: req, ConfigVersion: savecontract.Identity(), State: json.RawMessage(`{"level":100,"odyssey_graduated":true,"odyssey_graduation_reward_owed":8300,"future":"keep"}`)}, 24)
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = store.CommitCharacterEvent(ctx, account, role.ID, savecontract.Identity(), "odyssey-graduate-reward-v1", "odyssey-graduate-reward-v1", func(r Character) (json.RawMessage, json.RawMessage, error) {
				proof, _ := json.Marshal(inventory.AwardReceipt{Template: legacyTemplate, Amount: 1})
				return r.State, proof, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			s := character.ProgressionService{Store: store, Rules: character.GrowthRules{LevelCap: 100}, Odyssey: &catalog.OdysseyGrowth{ClearLevels: map[uint32]byte{1: 115}, GraduateReward: 8200}, CompletionRewards: &catalog.OdysseyCompletionRewards{Honor: catalog.OdysseyCompletionItem{Template: 8300, Count: 1}}, CompletionAwarder: &inventory.Awarder{Catalog: catalog.LootCatalog{Items: map[uint32]catalog.LootItem{8300: {ID: 8300, Kind: "stackable", StackableType: "[booster]", StackLimit: 1}}}}}
			for attempt := 0; attempt < 2; attempt++ {
				next, applied, err := s.OdysseyHonorMail(ctx, role)
				if err != nil || applied != (attempt == 0) {
					t.Fatal(applied, err)
				}
				var doc map[string]json.RawMessage
				_ = json.Unmarshal(next.State, &doc)
				if string(doc["future"]) != `"keep"` || string(doc["odyssey_graduation_reward_owed"]) != "0" {
					t.Fatal(string(next.State))
				}
				role = next
			}
			messages, err := store.Mailbox(ctx, account, role.ID)
			want := 0
			if legacyTemplate != 8300 {
				want = 1
			}
			if err != nil || len(messages) != want {
				t.Fatal("wrong legacy suppression or replay", messages, err)
			}
			if want == 1 && (!strings.Contains(messages[0].Text, "Level 100!") || len(messages[0].Assets) != 1) {
				t.Fatal(messages)
			}
		})
	}
	// Failure after the domain callback cannot clear debt or retain a receipt.
	store, ctx := sqlcTestStore(t)
	account, err := store.DevelopmentAccount(ctx, "current-honor-rollback")
	if err != nil {
		t.Fatal(err)
	}
	role, err := store.CreateCharacter(ctx, Character{AccountID: account, Name: "RollbackHonor", Request: []byte("fixture"), ConfigVersion: savecontract.Identity(), State: json.RawMessage(`{"level":100,"odyssey_graduation_reward_owed":8300}`)}, 24)
	if err != nil {
		t.Fatal(err)
	}
	before := append([]byte(nil), role.State...)
	_, applied, err := store.CommitOdysseyHonorMail(ctx, account, role.ID, savecontract.Identity(), 8300, func(r Character, _ bool) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
		return json.RawMessage(`{"level":100,"odyssey_graduation_reward_owed":0}`), json.RawMessage(`{"template":8300,"level":100}`), json.RawMessage(`{"stack":{}}`), nil
	})
	if err == nil || applied {
		t.Fatal("invalid attachment committed", err)
	}
	db := store.engine.(*sqliteEngine).db
	var state []byte
	if err = db.QueryRowContext(ctx, `SELECT state FROM characters WHERE id=?`, role.ID).Scan(&state); err != nil || string(state) != string(before) {
		t.Fatal("failed honor cleared debt", err)
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM character_events WHERE character_id=? AND event_key=?`, role.ID, OdysseyHonorMailEvent).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
	// The same key remains retryable after failure.
	_, applied, err = store.CommitOdysseyHonorMail(ctx, account, role.ID, savecontract.Identity(), 8300, func(r Character, _ bool) (json.RawMessage, json.RawMessage, json.RawMessage, error) {
		item, _ := json.Marshal(inventory.MailItem{Stack: &inventory.BagItem{Template: 8300, Amount: 1, ExpireTime: inventory.GrantExpireTime}})
		return json.RawMessage(`{"level":100,"odyssey_graduation_reward_owed":0}`), json.RawMessage(`{"template":8300,"level":100}`), item, nil
	})
	if err != nil || !applied {
		t.Fatal("honor retry failed", applied, err)
	}
}

func TestOdysseyCurrentGiftsSQLiteLockedReplay(t *testing.T) {
	store, ctx := sqlcTestStore(t)
	account, err := store.DevelopmentAccount(ctx, "current-gifts")
	if err != nil {
		t.Fatal(err)
	}
	req := append([]byte{0, 4, 0, 0, 0}, []byte("test")...)
	req = append(req, 0, 0, 0, 0, 0, 0, 255, 0, 1, 0, 2, 0)
	for len(req)%8 != 0 {
		req = append(req, 0)
	}
	role, err := store.CreateCharacter(ctx, Character{AccountID: account, Name: "CurrentGifts", Request: req, ConfigVersion: savecontract.Identity(), State: json.RawMessage(`{"level":40,"inventory":{"version":"ordinary-bag-v1","gold":321},"future":"keep"}`)}, 24)
	if err != nil {
		t.Fatal(err)
	}
	s := character.ProgressionService{Store: store, Odyssey: &catalog.OdysseyGrowth{Gifts: map[byte]uint32{20: 8101, 40: 8102}}, CompletionAwarder: &inventory.Awarder{Catalog: catalog.LootCatalog{Items: map[uint32]catalog.LootItem{8101: {ID: 8101, Kind: "stackable", StackableType: "[waste]", StackLimit: 5}, 8102: {ID: 8102, Kind: "stackable", StackableType: "[booster selection]", StackLimit: 5}}}, Rules: inventory.BagRules{Slots: map[string][2]uint16{"[waste]": {65, 66}, "[booster selection]": {67, 68}}, MissingStackLimit: 1}}}
	for attempt := 0; attempt < 2; attempt++ {
		next, changed, pending := s.OdysseyGifts(ctx, role)
		if len(pending) != 0 || changed != (attempt == 0) {
			t.Fatal(changed, pending)
		}
		role = next
	}
	bag, err := inventory.ReadBag(role.State)
	if err != nil || len(bag.Items) != 2 || bag.Items[0].Amount != 1 || bag.Items[1].Amount != 1 {
		t.Fatal("gift replay repeated award", bag, err)
	}
	// Eligibility is rechecked on the locked row, even if a snapshot claims a
	// higher level than the persisted character.
	s.Odyssey.Gifts[80] = 8101
	var doc map[string]json.RawMessage
	_ = json.Unmarshal(role.State, &doc)
	doc["level"] = json.RawMessage(`100`)
	role.State, _ = json.Marshal(doc)
	_, changed, pending := s.OdysseyGifts(ctx, role)
	if changed || len(pending) != 1 || errors.Is(pending[0], ErrMailFull) {
		t.Fatal("snapshot bypassed locked level", changed, pending)
	}
}
