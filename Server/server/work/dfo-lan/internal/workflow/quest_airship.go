package workflow

import (
	"context"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"dfolan/internal/inventory"
	"dfolan/internal/quest"
	"dfolan/internal/world"
	"encoding/json"
	"fmt"
	"time"
)

// UseAirshipItem validates the locked ordinary role and unlimited item, then
// commits the source destination and actual use objective together.
func (s *QuestService) UseAirshipItem(ctx context.Context, role database.Character, r protocol.AirshipActionRequest, old database.WorldState, received time.Time, towns *world.Service) (database.QuestItemUseCommit, error) {
	d, sourceErr := s.Quest.Catalog.Definition(12122)
	ok := sourceErr == nil
	if !ok || !quest.AirshipItemObjective(d) || s.Store == nil || towns == nil {
		return database.QuestItemUseCommit{}, fmt.Errorf("airship quest source unavailable")
	}
	return s.Store.CommitQuestItemUse(ctx, role.AccountID, role.ID, 12122, quest.SingleUseAirship, old, received, database.QuestItemUseSource{Template: 10312154, Action: 206, Slot: r.Slot, Container: r.Container}, func(current database.Character, at database.WorldState) (database.WorldPosition, error) {
		if character.CreatedAsOdyssey(current) {
			return at.Position, fmt.Errorf("ordinary airship quest action required")
		}
		var state character.State
		if err := json.Unmarshal(current.State, &state); err != nil {
			return at.Position, err
		}
		if uint32(state.Level) < d.MinimumLevel || uint32(state.Level) > d.MaximumLevel {
			return at.Position, fmt.Errorf("airship quest level requirement not met")
		}
		bag, err := inventory.ReadBag(current.State)
		if err != nil {
			return at.Position, err
		}
		if _, err = inventory.AirshipActionOwnedItem(bag, r, time.Now()); err != nil {
			return at.Position, err
		}
		if err = towns.ValidateRestoredPosition(state.Level, false, at.Position); err != nil {
			return at.Position, err
		}
		next := database.WorldPosition{Town: 76, Area: 0}
		pos, found := towns.NPCPosition(next, 100000198)
		if !found {
			return at.Position, fmt.Errorf("source airship completion NPC absent")
		}
		next.X, next.Y = pos[0], pos[1]
		if err = towns.ValidatePosition(state.Level, false, next); err != nil {
			return at.Position, err
		}
		return next, nil
	})
}
