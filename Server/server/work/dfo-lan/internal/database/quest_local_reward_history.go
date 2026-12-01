package database

import "context"

// CompletedQuestRewardIDsBefore reads server-owned reward receipts, rather
// than trusting a client's completed-list or the status of a skipped quest.
func (s *Store) CompletedQuestRewardIDsBefore(ctx context.Context, account, id, cutoff int64) ([]uint32, error) {
	rows, err := s.localQuestQuery(ctx, `SELECT r.quest_id
 FROM character_quest_rewards r
 JOIN character_quests q ON q.character_id=r.character_id AND q.quest_id=r.quest_id
 JOIN characters c ON c.id=r.character_id
 WHERE c.account_id=?1 AND c.id=?2 AND c.deleted_at IS NULL
 AND q.status='completed' AND r.created_at < (?3 * 1000000)
 ORDER BY r.quest_id`, account, id, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uint32
	for rows.Next() {
		var quest uint32
		if err = rows.Scan(&quest); err != nil {
			return nil, err
		}
		ids = append(ids, quest)
	}
	return ids, rows.Err()
}
