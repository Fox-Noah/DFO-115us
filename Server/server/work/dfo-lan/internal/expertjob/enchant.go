package expertjob

import (
	"context"
	crand "crypto/rand"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand"
)

// EnchantEventModel is the character-event model name for enchant receipts.
// The event key is unique per accepted request (store handle + sequence),
// so a retry cannot double-consume while a genuinely repeated request with
// the same key replays the stored receipt instead of paying again.
const EnchantEventModel = "expertjob-enchant-v1"

// EnchantSource is the equipment-kind lookup the transaction needs; the
// real GearCatalog satisfies it.
type EnchantSource interface {
	EquipmentKind(id uint32) (string, error)
}

// EnchanterJobQuest is the tail of the PVF job-change chain
// (n_quest/expertjob/normal_60_expert_job_enchanter_5.qst): its completion is
// the proven marker that the character became an enchanter. The expert-job
// subtree initializes lazily from it on first use, so characters whose
// job change predates this feature need no migration.
const EnchanterJobQuest uint16 = 11009

// EnchantService owns the CMD593 enchant transaction.
type EnchantService struct {
	Store   *database.Store
	Catalog *Catalog
	Source  EnchantSource

	// IsEnchanter reports whether the character's job-change chain tail is
	// completed; it initializes the absent state subtree instead of refusing.
	// Nil means the persisted subtree is the only authority.
	IsEnchanter func(ctx context.Context, account, id int64) (bool, error)

	// EnduranceRoll draws the per-use wear inside [reduceLo, reduceHi].
	// Tests substitute a deterministic roll.
	EnduranceRoll func(lo, hi uint32) uint32
}

// EnchantReceipt is the persisted result of one committed enchant.
type EnchantReceipt struct {
	RecipeID   uint32 `json:"recipe_id"`
	CardID     uint32 `json:"card_id"`
	CardSlot   uint16 `json:"card_slot"`
	TargetSlot uint16 `json:"target_slot"`
	Endurance  uint32 `json:"endurance"`
	Exp        uint32 `json:"exp"`
	Level      uint32 `json:"level"`
	EventKey   string `json:"event_key"`
	Source     string `json:"source"`
}

// EnchantOutcome bundles what the wire layer needs after commit.
type EnchantOutcome struct {
	Receipt   EnchantReceipt
	Equipment inventory.BagEquipment // target item after the write
}

// enchantRoll draws 1..hi-lo+1 around lo with a crypto seed, matching the
// observed single roll (-2 inside [1,3]).
func defaultEnduranceRoll(lo, hi uint32) uint32 {
	var seed [8]byte
	if _, e := crand.Read(seed[:]); e != nil {
		return lo
	}
	r := rand.New(rand.NewSource(int64(binary.LittleEndian.Uint64(seed[:]))))
	return lo + uint32(r.Intn(int(hi-lo+1)))
}

// Enchant runs one enchant-store recipe inside the shared character+account
// transaction: card + recipe materials leave the bag, the card id lands on
// the equipment record, endurance wears down, enchanter exp accrues, and the
// receipt persists as the event outcome in the same commit. The event key is
// derived from the request itself, so a network-level replay of the
// identical packet replays the stored receipt instead of consuming twice;
// a different enchant carries different request bytes.
func (s *EnchantService) Enchant(
	ctx context.Context,
	role database.Character,
	req protocol.EnchantStoreRequest,
) (database.Character, inventory.AccountMaterials, EnchantOutcome, bool, error) {
	var out EnchantOutcome
	var empty inventory.AccountMaterials
	fail := func(e error) (database.Character, inventory.AccountMaterials, EnchantOutcome, bool, error) {
		return role, empty, out, false, e
	}
	if s == nil || s.Store == nil || s.Catalog == nil || s.Source == nil {
		return fail(fmt.Errorf("enchant service unavailable"))
	}
	recipe, section, ok := s.Catalog.RecipeSection(req.RecipeID)
	if !ok {
		return fail(fmt.Errorf("unknown enchant recipe"))
	}
	if recipe.IntData != 0 && uint32(req.Mode) != recipe.IntData {
		return fail(fmt.Errorf("enchant recipe mode mismatch"))
	}
	roll := s.EnduranceRoll
	if roll == nil {
		roll = defaultEnduranceRoll
	}
	enchanterKnown := false
	if s.IsEnchanter != nil {
		known, e := s.IsEnchanter(ctx, role.AccountID, role.ID)
		if e != nil {
			return fail(e)
		}
		enchanterKnown = known
	}
	key := fmt.Sprintf("enchant-%x-%d-%d-%d", req.StoreRef, req.RecipeID, req.TargetSlot, req.CardSlot)
	saved, applied, e := s.Store.CommitCharacterEventTx(ctx, role.AccountID, role.ID, role.ConfigVersion,
		key, EnchantEventModel,
		func(tx *database.Tx, current database.Character) (json.RawMessage, json.RawMessage, error) {
			rawCounts, e := tx.LockAccountMaterials(ctx)
			if e != nil {
				return nil, nil, e
			}
			materials, e := inventory.ReadAccountMaterials(rawCounts)
			if e != nil {
				return nil, nil, e
			}
			b, e := inventory.ReadBag(current.State)
			if e != nil {
				return nil, nil, e
			}
			expert, e := ReadState(current.State)
			if e != nil {
				return nil, nil, e
			}
			if expert.Job == "" && enchanterKnown {
				// First enchant after the historical job change: seed the
				// subtree at full device endurance inside the same commit.
				expert = State{Job: JobEnchanter, Endurance: s.Catalog.EnduranceInitial}
			}
			if expert.Job != JobEnchanter {
				return nil, nil, fmt.Errorf("character is not an enchanter")
			}
			level := s.Catalog.LevelForExp(expert.Exp)
			if level < 1 {
				level = 1
			}
			if level < section.ExpertJobLevel || level < recipe.ExpertJobLevel {
				return nil, nil, fmt.Errorf("enchanter level too low")
			}
			if expert.Endurance == 0 {
				return nil, nil, fmt.Errorf("enchant device endurance exhausted")
			}

			// Card slot: stackable, whitelisted for this rarity section,
			// defined by the card catalog.
			var cardRow *inventory.BagItem
			for i := range b.Items {
				if b.Items[i].Slot == req.CardSlot {
					cardRow = &b.Items[i]
					break
				}
			}
			if cardRow == nil {
				return nil, nil, fmt.Errorf("no item in card slot")
			}
			if _, whitelisted := section.Cards[cardRow.Template]; !whitelisted {
				return nil, nil, fmt.Errorf("card not accepted by recipe")
			}
			card, defined := s.Catalog.Cards[cardRow.Template]
			if !defined {
				return nil, nil, fmt.Errorf("card missing from catalog")
			}

			// Target slot: bag equipment whose kind the card accepts.
			var target *inventory.BagEquipment
			for i := range b.Equipment {
				if b.Equipment[i].Slot == req.TargetSlot {
					target = &b.Equipment[i]
					break
				}
			}
			if target == nil {
				return nil, nil, fmt.Errorf("no equipment in target slot")
			}
			kind, e := s.Source.EquipmentKind(target.Template)
			if e != nil {
				return nil, nil, fmt.Errorf("target kind unknown")
			}
			accepted := false
			for _, part := range card.Parts {
				if part == kind {
					accepted = true
					break
				}
			}
			if !accepted {
				return nil, nil, fmt.Errorf("card does not fit equipment part")
			}

			// Consume the card stack unit.
			items := make([]inventory.BagItem, 0, len(b.Items))
			consumed := false
			for _, it := range b.Items {
				if it.Slot == req.CardSlot {
					if it.Amount == 0 {
						return nil, nil, fmt.Errorf("card stack empty")
					}
					consumed = true
					if it.Amount > 1 {
						it.Amount--
						items = append(items, it)
					}
					continue
				}
				items = append(items, it)
			}
			if !consumed {
				return nil, nil, fmt.Errorf("no item in card slot")
			}
			b.Items = items

			// Consume recipe materials from the bag stacks only — the capture
			// shows the solvent/crystal amounts leaving ordinary slots while
			// the account material storage stays untouched.
			order := make([]uint32, 0, len(recipe.Inputs))
			for t := range recipe.Inputs {
				order = append(order, t)
			}
			for i := 0; i < len(order); i++ {
				for j := i + 1; j < len(order); j++ {
					if order[j] < order[i] {
						order[i], order[j] = order[j], order[i]
					}
				}
			}
			for _, template := range order {
				need := recipe.Inputs[template]
				items = b.Items[:0]
				for _, it := range b.Items {
					if need > 0 && it.Template == template && it.Amount > 0 {
						take := it.Amount
						if take > need {
							take = need
						}
						it.Amount -= take
						need -= take
						if it.Amount == 0 {
							continue
						}
					}
					items = append(items, it)
				}
				b.Items = items
				if need > 0 {
					return nil, nil, fmt.Errorf("recipe materials short")
				}
			}

			// Write the card id into the enchant cell (record offset 14).
			row := inventory.EquipmentRow(*target)
			binary.LittleEndian.PutUint32(row[14:], cardRow.Template)
			target.Record = append([]byte(nil), row[:]...)

			// Expert-job bookkeeping.
			wear := roll(s.Catalog.EnduranceReduce[0], s.Catalog.EnduranceReduce[1])
			if wear >= expert.Endurance {
				expert.Endurance = 0
			} else {
				expert.Endurance -= wear
			}
			expert.Exp += s.Catalog.CardExp(level, card.Rarity)
			newLevel := s.Catalog.LevelForExp(expert.Exp)

			state, e := inventory.SaveBag(current.State, b)
			if e != nil {
				return nil, nil, e
			}
			state, e = SaveState(state, expert)
			if e != nil {
				return nil, nil, e
			}
			updatedCounts, e := materials.Save()
			if e != nil {
				return nil, nil, e
			}
			if e = tx.SaveAccountMaterials(ctx, updatedCounts); e != nil {
				return nil, nil, e
			}
			out = EnchantOutcome{
				Receipt: EnchantReceipt{
					RecipeID:   req.RecipeID,
					CardID:     cardRow.Template,
					CardSlot:   req.CardSlot,
					TargetSlot: req.TargetSlot,
					Endurance:  expert.Endurance,
					Exp:        expert.Exp,
					Level:      newLevel,
					EventKey:   key,
					Source:     s.Catalog.SourceChecksum,
				},
				Equipment: *target,
			}
			// Validate wire serializers inside the transaction so a malformed
			// row can never reach the client after commit.
			if _, e = protocol.EnchantStoreSuccess(cardRow.Template, expert.Endurance, newLevel); e != nil {
				return nil, nil, e
			}
			if _, e = protocol.InventoryRestore(b.Rows(), b.Expansion); e != nil {
				return nil, nil, e
			}
			receipt, e := json.Marshal(out.Receipt)
			return state, receipt, e
		})
	if e != nil {
		return fail(e)
	}
	rawReceipt, e := s.Store.CharacterEventReceipt(ctx, role.AccountID, role.ID, key)
	if e != nil {
		return fail(e)
	}
	if e = json.Unmarshal(rawReceipt, &out.Receipt); e != nil {
		return fail(e)
	}
	if out.Receipt.EventKey != key ||
		out.Receipt.CardID == 0 || out.Receipt.RecipeID != req.RecipeID {
		return fail(fmt.Errorf("enchant receipt conflict"))
	}
	rawCounts, e := s.Store.AccountMaterials(ctx, role.AccountID)
	if e != nil {
		return fail(e)
	}
	materials, e := inventory.ReadAccountMaterials(rawCounts)
	if e != nil {
		return fail(e)
	}
	saved.WireID = role.WireID
	return saved, materials, out, applied, nil
}
