package database

import (
	"context"
	"dfolan/internal/quest"
	"fmt"
	"strings"
)

const QuestQuestionPrefix = "question-choice-v1:"

type QuestAnswerRequirement = quest.QuestAnswerRequirement

// Source eligibility and alternative answers are checked inside the same
// character lock as acceptance. Availability is only a presentation snapshot.
type QuestAcceptanceConditions = quest.QuestAcceptanceConditions

func checkQuestAcceptance(ctx context.Context, tx *localQuestTx, role Character, c *QuestAcceptanceConditions) error {
	if c == nil {
		return nil
	}
	if c.CheckRole != nil {
		if err := c.CheckRole(role); err != nil {
			return err
		}
	}
	for _, q := range c.Excluded {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quests WHERE character_id=?1 AND quest_id=?2)`, role.ID, q).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("quest collision condition not met")
		}
	}
	for _, a := range c.Answers {
		var matches bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM character_quest_answers a JOIN character_quests q USING(character_id,quest_id) WHERE a.character_id=?1 AND a.quest_id=?2 AND a.answer=?3 AND a.progress_model LIKE ?4 AND q.progress_model LIKE ?4 AND q.status='completed')`, role.ID, a.Quest, a.Answer, QuestQuestionPrefix+"%").Scan(&matches); err != nil {
			return err
		}
		if !matches {
			return fmt.Errorf("completed quest answer prerequisite not met")
		}
	}
	return nil
}

// Only a completed parent exposes its stored choice to successor eligibility.
func (s *Store) CompletedQuestAnswers(ctx context.Context, account, id int64) (map[uint16]QuestAnswerRequirement, error) {
	rows, err := s.localQuestQuery(ctx, `SELECT a.quest_id,a.answer,a.progress_model FROM character_quest_answers a JOIN character_quests q USING(character_id,quest_id) JOIN characters c ON c.id=q.character_id WHERE c.account_id=?1 AND c.id=?2 AND c.deleted_at IS NULL AND q.status='completed' AND q.progress_model LIKE 'question-choice-v1:%' AND a.progress_model LIKE 'question-choice-v1:%'`, account, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uint16]QuestAnswerRequirement{}
	for rows.Next() {
		var a QuestAnswerRequirement
		if err = rows.Scan(&a.Quest, &a.Answer, &a.Model); err != nil {
			return nil, err
		}
		out[a.Quest] = a
	}
	return out, rows.Err()
}

// Persist the zero-based source choice and readiness atomically. Repeating the
// same choice is harmless; replacing it requires abandoning the active quest.
func (s *Store) RecordQuestAnswer(ctx context.Context, account, id int64, qid uint16, answer byte, options uint32, model string, check func(Character) error) error {
	if options == 0 || options > 256 || uint32(answer) >= options || len(model) <= len(QuestQuestionPrefix) || model[:len(QuestQuestionPrefix)] != QuestQuestionPrefix {
		return fmt.Errorf("invalid source question choice")
	}
	tx, err := s.beginLocalQuest(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	role := Character{ID: id, AccountID: account}
	if err = tx.QueryRow(ctx, `SELECT state,profession FROM characters WHERE account_id=?1 AND id=?2 AND deleted_at IS NULL`, account, id).Scan(&role.State, &role.Profession); err != nil {
		return err
	}
	if check != nil {
		if err = check(role); err != nil {
			return err
		}
	}
	var status, stored string
	var progress uint32
	if err = tx.QueryRow(ctx, `SELECT status,progress,progress_model FROM character_quests WHERE character_id=?1 AND quest_id=?2`, id, qid).Scan(&status, &progress, &stored); err != nil {
		return err
	}
	if status != "accepted" || !strings.HasPrefix(stored, QuestQuestionPrefix) || progress > 1 {
		return fmt.Errorf("question is not active under current source")
	}
	if _, err = tx.Exec(ctx, `INSERT INTO character_quest_answers(character_id,quest_id,answer,progress_model) VALUES(?1,?2,?3,?4) ON CONFLICT DO NOTHING`, id, qid, answer, model); err != nil {
		return err
	}
	var saved byte
	var savedModel string
	if err = tx.QueryRow(ctx, `SELECT answer,progress_model FROM character_quest_answers WHERE character_id=?1 AND quest_id=?2`, id, qid).Scan(&saved, &savedModel); err != nil {
		return err
	}
	if saved != answer || !strings.HasPrefix(savedModel, QuestQuestionPrefix) {
		return fmt.Errorf("question choice already recorded or source changed")
	}
	if _, err = tx.Exec(ctx, `UPDATE character_quest_answers SET progress_model=?3 WHERE character_id=?1 AND quest_id=?2`, id, qid, model); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE character_quests SET progress=0,progress_model=?3 WHERE character_id=?1 AND quest_id=?2`, id, qid, model); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
