package quest

import (
	"context"
	"dfolan/internal/character"
	"encoding/json"
	"time"
)

const QuestQuestionPrefix = "question-choice-v1:"
const QuestSequencePrefix = "sequential-quest-clear-v1:"
const QuestSeekMeetProgressModel = "seek-items-and-meet-npc-remaining-v1"

type QuestAnswerRequirement struct {
	Quest  uint16
	Answer byte
	Model  string
}
type QuestAcceptanceConditions struct {
	Answers   []QuestAnswerRequirement
	Excluded  []uint16
	CheckRole func(character.Character) error
}
type QuestAcceptance struct {
	ID      uint16
	Initial uint32
	Model   string
}
type QuestSequenceStep struct {
	QuestAcceptance
	RewardModel string
}
type QuestSequencePlan struct {
	Parent uint16
	Model  string
	Steps  []QuestSequenceStep
}
type QuestTargetMatch struct {
	Quest  QuestAcceptance
	Goal   uint16
	Amount uint32
}
type QuestTriggerObjective struct {
	ID      uint16
	Model   string
	Advance func(character.Character, json.RawMessage, uint32) (uint32, error)
}
type QuestItemObjective struct {
	ID    uint16
	Model string
	Ready func(character.Character, json.RawMessage) (bool, error)
}
type DungeonObjectiveCheck struct {
	Sequence         *QuestSequencePlan
	Ready            func(character.Character, json.RawMessage) (bool, error)
	ExpectedProgress uint32
}
type CharacterQuestCondition func(character.Character) ([]uint16, error)
type LocalQuestRewardCommit struct {
	Character        character.Character
	Receipt          json.RawMessage
	Applied          bool
	AccountMaterials json.RawMessage
}

// LocalStore extends the upstream persistence contract without coupling the
// quest domain to a SQL driver. Existing upstream consumers retain Store.
type LocalStore interface {
	RefreshQuestSequence(context.Context, int64, int64, QuestSequencePlan) error
	CompleteLocalQuestObjective(context.Context, int64, int64, uint16, string) (bool, error)
	RecordLocalQuestMapClear(context.Context, int64, int64, string, uint32, string, []uint16) (bool, error)
	AbandonLocalQuest(context.Context, int64, int64, uint16) error
	AcceptQuestBundleConditioned(context.Context, int64, int64, uint16, uint32, uint32, [][]uint32, uint32, string, []QuestAcceptance, *QuestAcceptanceConditions) (QuestState, error)
	AcceptSequentialQuestConditioned(context.Context, int64, int64, uint32, uint32, [][]uint32, QuestSequencePlan, *QuestAcceptanceConditions) (QuestState, error)
	OwnedDependentQuest(context.Context, int64, int64, uint16, uint16) (QuestState, error)
	RefreshDependentQuest(context.Context, int64, int64, uint16, string, []QuestAcceptance) error
	CompletedQuestAnswers(context.Context, int64, int64) (map[uint16]QuestAnswerRequirement, error)
	RecordQuestAnswer(context.Context, int64, int64, uint16, byte, uint32, string, func(character.Character) error) error
	RefreshQuestTriggerObjectives(context.Context, int64, int64, []QuestTriggerObjective) ([]uint16, error)
	RefreshItemQuestObjectives(context.Context, int64, int64, []QuestItemObjective) ([]uint16, error)
	RecordQuestSequenceRoomClear(context.Context, int64, int64, string, uint32, string, uint16, QuestSequencePlan, time.Time) (bool, error)
	RecordQuestDungeonObjective(context.Context, int64, int64, string, time.Time, uint16, string) (bool, error)
	RecordQuestDungeonObjectiveChecked(context.Context, int64, int64, string, time.Time, uint16, string, DungeonObjectiveCheck) (bool, error)
	RecordQuestEnemyDeath(context.Context, int64, int64, string, uint16, time.Time, []QuestAcceptance, ...QuestTargetMatch) (bool, error)
}

type LocalRewardStore interface {
	CommitLocalQuestRewardConditioned(context.Context, int64, int64, uint16, string, string, CharacterQuestCondition, func(character.Character) (json.RawMessage, json.RawMessage, error), ...uint16) (LocalQuestRewardCommit, error)
	CommitQuestRewardWithMaterialsConditioned(context.Context, int64, int64, uint16, string, string, CharacterQuestCondition, func(character.Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error)) (LocalQuestRewardCommit, error)
	CommitLocalQuestSequenceRewardConditioned(context.Context, int64, int64, uint16, string, string, QuestSequencePlan, CharacterQuestCondition, func(character.Character, json.RawMessage) (json.RawMessage, json.RawMessage, json.RawMessage, error)) (LocalQuestRewardCommit, error)
}
