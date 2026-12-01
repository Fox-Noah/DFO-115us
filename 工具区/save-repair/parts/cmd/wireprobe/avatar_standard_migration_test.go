package main

import (
	"encoding/binary"
	"encoding/json"

	"testing"

	"dfolan/internal/inventory"

	"github.com/stretchr/testify/require"
)

func TestNormalizeAvatarClosetStandardMirrorsPhysicalRowWithoutSecondRefund(t *testing.T) {
	standard, old := standardClosetFixture(t)
	ledger := avatarClosetLedger{Version: 1, Items: []avatarClosetLedgerEntry{
		{Seq: 1, Op: avatarClosetLedgerPut, ClosetSlot: 0, BagSlot: old.Slot, Item: old.Template},
	}}
	backing := avatarClosetBacking{Version: 1, Items: []avatarClosetBackingEntry{
		{ClosetSlot: 0, BagSlot: old.Slot, Row: old},
	}}
	before := standardClosetState(t, ledger, backing, []inventory.BagEquipment{old})
	bag, err := inventory.ReadBag(before)
	require.NoError(t, err)
	normalized, physicalRefund, changed, err := standard.Normalize(bag.Special[1][0])
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, []uint32{42001, 42002}, physicalRefund)
	bag.Special[1][0] = normalized
	after, err := inventory.SaveBag(before, bag)
	require.NoError(t, err)
	result, refund, count, err := normalizeAvatarClosetStandard(before, after, standard)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Empty(t, refund, "the physical row already returned the two owned emblems")
	got, err := readAvatarClosetBacking(result)
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	require.Equal(t, normalized, got.Items[0].Row, "backing must be the newly saved physical instance")
	require.Equal(t, old.Slot, got.Items[0].BagSlot)
	again, refund, count, err := normalizeAvatarClosetStandard(result, result, standard)
	require.NoError(t, err)
	require.Zero(t, count)
	require.Empty(t, refund)
	require.Equal(t, result, again)
}

func TestNormalizeAvatarClosetStandardSoleBackingReturnsEmblemsOnce(t *testing.T) {
	standard, old := standardClosetFixture(t)
	ledger := avatarClosetLedger{Version: 1, Items: []avatarClosetLedgerEntry{
		{Seq: 1, Op: avatarClosetLedgerPut, ClosetSlot: 0, BagSlot: old.Slot, Item: old.Template},
	}}
	before := standardClosetState(t, ledger, avatarClosetBacking{Version: 1, Items: []avatarClosetBackingEntry{
		{ClosetSlot: 0, BagSlot: old.Slot, Row: old},
	}}, nil)
	want, _, _, err := standard.Normalize(old)
	require.NoError(t, err)
	result, refund, count, err := normalizeAvatarClosetStandard(before, before, standard)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Equal(t, []uint32{42001, 42002}, refund)
	got, err := readAvatarClosetBacking(result)
	require.NoError(t, err)
	require.Equal(t, want, got.Items[0].Row)
	require.Equal(t, byte(1), got.Items[0].Row.Record[85])
	again, refund, count, err := normalizeAvatarClosetStandard(result, result, standard)
	require.NoError(t, err)
	require.Zero(t, count)
	require.Empty(t, refund)
	require.Equal(t, result, again, "repeated normalization must be byte-stable")
}

func TestNormalizeAvatarClosetStandardPreservesInactiveAndUnrelatedState(t *testing.T) {
	standard, old := standardClosetFixture(t)
	ledger := avatarClosetLedger{Version: 1, Items: []avatarClosetLedgerEntry{
		{Seq: 1, Op: avatarClosetLedgerPut, ClosetSlot: 0, BagSlot: old.Slot, Item: old.Template},
		{Seq: 2, Op: avatarClosetLedgerPut, ClosetSlot: 1, BagSlot: 42, Item: old.Template},
		{Seq: 3, Op: avatarClosetLedgerTake, ClosetSlot: 1, BagSlot: 42, Item: old.Template},
		{Seq: 4, Op: avatarClosetLedgerPut, ClosetSlot: 3, BagSlot: 44, Item: old.Template + 1},
	}}
	backing := avatarClosetBacking{Version: 1, Items: []avatarClosetBackingEntry{
		{ClosetSlot: 0, BagSlot: old.Slot, Row: old}, // sole active owned item
		{ClosetSlot: 1, BagSlot: 42, Row: old},       // taken item; stale backing is not ownership
		{ClosetSlot: 2, BagSlot: 43, Row: old},       // no ledger ownership
		{ClosetSlot: 3, BagSlot: 44, Row: old},       // ledger now owns another template
	}}
	before := standardClosetState(t, ledger, backing, nil)
	// Other parts of the same migration have already updated top-level fields.
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(before, &fields))
	fields["future"] = json.RawMessage(`{"keep":[1,2],"updated":true}`)
	fields["escrow"] = json.RawMessage(`{"42003":4}`)
	after, err := json.Marshal(fields)
	require.NoError(t, err)
	result, refund, count, err := normalizeAvatarClosetStandard(before, after, standard)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Equal(t, []uint32{42001, 42002}, refund)
	got, err := readAvatarClosetBacking(result)
	require.NoError(t, err)
	require.Len(t, got.Items, 4)
	for i := 1; i < len(backing.Items); i++ {
		require.Equal(t, backing.Items[i], got.Items[i], "inactive/orphan/mismatched backing must remain untouched")
	}
	var actual map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(result, &actual))
	for key, value := range fields {
		if key != avatarClosetBackingKey {
			require.JSONEq(t, string(value), string(actual[key]), "unrelated field %s changed", key)
		}
	}
}

// Two closet slots can own the same template while only the first has a bar
// row. The existing restore planner resolves the second from its own backing;
// it must not copy the first physical instance over both owned items.
func TestNormalizeAvatarClosetStandardSameTemplateBackingsAreDistinctInstances(t *testing.T) {
	standard, physical := standardClosetFixture(t)
	sole := physical
	sole.Slot = 42
	sole.AvatarOptions = append([]byte(nil), physical.AvatarOptions...)
	binary.LittleEndian.PutUint32(sole.AvatarOptions[2:], 43001)
	binary.LittleEndian.PutUint32(sole.AvatarOptions[8:], 43002)
	sole.ExtraFields = map[string]json.RawMessage{"private_dye": json.RawMessage(`{"color":99}`)}
	ledger := avatarClosetLedger{Version: 1, Items: []avatarClosetLedgerEntry{
		{Seq: 1, Op: avatarClosetLedgerPut, ClosetSlot: 0, BagSlot: physical.Slot, Item: physical.Template},
		{Seq: 2, Op: avatarClosetLedgerPut, ClosetSlot: 1, BagSlot: sole.Slot, Item: sole.Template},
	}}
	before := standardClosetState(t, ledger, avatarClosetBacking{Version: 1, Items: []avatarClosetBackingEntry{
		{ClosetSlot: 0, BagSlot: physical.Slot, Row: physical},
		{ClosetSlot: 1, BagSlot: sole.Slot, Row: sole},
	}}, []inventory.BagEquipment{physical})
	live, injected, err := avatarClosetSetPlan(before)
	require.NoError(t, err)
	require.Len(t, live, 1)
	require.Len(t, injected, 1, "restore already treats the second backing as a distinct item")
	bag, err := inventory.ReadBag(before)
	require.NoError(t, err)
	bag.Special[1][0], _, _, err = standard.Normalize(bag.Special[1][0])
	require.NoError(t, err)
	after, err := inventory.SaveBag(before, bag)
	require.NoError(t, err)
	result, refund, count, err := normalizeAvatarClosetStandard(before, after, standard)
	require.NoError(t, err)
	require.Equal(t, 2, count)
	require.Equal(t, []uint32{43001, 43002}, refund, "only the backing-only instance's own emblems are still owed")
	got, err := readAvatarClosetBacking(result)
	require.NoError(t, err)
	want, _, _, err := standard.Normalize(sole)
	require.NoError(t, err)
	require.Equal(t, want, got.Items[1].Row, "same-template items must keep their individual metadata")
}
