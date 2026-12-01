package database

import (
	"context"
	"encoding/json"
)

// achievementEventModel is the character_events model owned by the achievement
// domain. It is versioned so a later layout can be rejected instead of being
// silently reinterpreted.
const achievementEventModel = "achievement.v1"

// CommitAchievement owns the atomic, once-only persistence of one achievement
// domain event. It runs the caller's pure domain callback under the owning
// character's row lock and stores the resulting character state plus a receipt
// of the counters that moved.
//
// actionKey identifies the already committed domain action (for example one
// sell request or one completed quest). Repeating the same key never applies
// the callback again, which is what makes a duplicated request safe.
//
// The returned boolean reports whether this call applied the callback.
func (s *Store) CommitAchievement(ctx context.Context, account, characterID int64, version, actionKey string,
	apply func(Character) (json.RawMessage, json.RawMessage, error)) (Character, bool, error) {
	return s.CommitCharacterEvent(ctx, account, characterID, version, "achv:"+actionKey, achievementEventModel, apply)
}

// AchievementEventReceipt returns the stored counter receipt of one action key,
// or nil when the action was never counted.
func (s *Store) AchievementEventReceipt(ctx context.Context, account, characterID int64, actionKey string) (json.RawMessage, error) {
	return s.CharacterEventReceipt(ctx, account, characterID, "achv:"+actionKey)
}
