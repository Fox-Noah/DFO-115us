package database

import (
	"context"
	"dfolan/internal/savecontract"
	"encoding/json"
	"errors"
	"fmt"

	"time"
)

type QuestItemUseSource struct {
	Template  uint32 `json:"template"`
	Action    uint32 `json:"action"`
	Slot      uint16 `json:"slot"`
	Container byte   `json:"container"`
}

type QuestItemUseCommit struct {
	Character Character
	World     WorldState
	Applied   bool
}

// CommitQuestItemUse moves the owned character and satisfies a use objective
// in one transaction. apply is the source-backed server action policy and must
// validate the locked role, owned item and destination. It does not consume an
// unlimited item. The packet alone never changes progress.
func (s *Store) CommitQuestItemUse(ctx context.Context, account, id int64, qid uint16, model string, old WorldState, received time.Time, source QuestItemUseSource,
	apply func(Character, WorldState) (WorldPosition, error)) (QuestItemUseCommit, error) {
	var out QuestItemUseCommit
	if account <= 0 || id <= 0 || qid == 0 || qid == 65535 || model == "" || len(model) > 100 || old.Revision <= 0 || received.IsZero() || source.Template == 0 || source.Action == 0 || apply == nil {
		return out, fmt.Errorf("invalid quest item use")
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	c := &out.Character
	locked, lockErr := lockCharacter(ctx, tx.txHandle, account, id)
	*c = locked
	err = lockErr
	if err != nil {
		return out, err
	}
	var status, storedModel string
	var progress uint32
	var accepted time.Time
	err = tx.QueryRow(ctx, `SELECT status,progress,progress_model,accepted_at FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, qid).Scan(&status, &progress, &storedModel, &accepted)
	if err != nil {
		return out, err
	}
	if status != "accepted" || storedModel != model || progress > 1 || accepted.After(received) {
		return out, fmt.Errorf("quest item use does not belong to this acceptance")
	}
	var raw json.RawMessage
	err = tx.QueryRow(ctx, `SELECT position,revision FROM character_world WHERE character_id=?1`, id).Scan(&raw, &out.World.Revision)
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal(raw, &out.World.Position); err != nil {
		return out, err
	}
	// The key is tied to the persisted acceptance. A receipt from an abandoned
	// quest is not evidence for its later reacceptance.
	key := fmt.Sprintf("quest-item-use:%d:%d", qid, accepted.UnixMicro())
	var prior string
	err = tx.QueryRow(ctx, `SELECT model FROM character_events WHERE character_id=?1 AND event_key=?2`, id, key).Scan(&prior)
	if err == nil {
		if prior != model || progress != 0 {
			return out, fmt.Errorf("quest item use receipt mismatch")
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(err, ErrNotFound) {
		return out, err
	}
	if progress != 1 {
		return out, fmt.Errorf("quest ready without item use receipt")
	}
	if out.World.Revision != old.Revision {
		return out, ErrWorldConflict
	}
	next, err := apply(*c, out.World)
	if err != nil {
		return out, err
	}
	if next.Town == 0 {
		return out, fmt.Errorf("invalid quest item use destination")
	}
	nextRaw, err := json.Marshal(next)
	if err != nil {
		return out, err
	}
	receipt, err := json.Marshal(struct {
		Quest       uint16             `json:"quest"`
		Accepted    time.Time          `json:"accepted_at"`
		Before      WorldState         `json:"before"`
		Destination WorldPosition      `json:"destination"`
		Policy      string             `json:"policy"`
		Source      QuestItemUseSource `json:"source_item"`
	}{qid, accepted, out.World, next, model, source})
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `UPDATE character_world SET position=?2,revision=revision+1,updated_at=(CAST((julianday('now') - 2440587.5) * 86400000000 AS INTEGER)) WHERE character_id=?1`, id, nextRaw); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `UPDATE character_quests SET progress=0 WHERE character_id=?1 AND quest_id=?2`, id, qid); err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO character_events(character_id,event_key,model,outcome,config_version) VALUES(?1,?2,?3,?4,'`+savecontract.Identity()+`')`, id, key, model, receipt); err != nil {
		return out, err
	}
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.World.Position = next
	out.World.Revision++
	out.Applied = true
	return out, nil
}
