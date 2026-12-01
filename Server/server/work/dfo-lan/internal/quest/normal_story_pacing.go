package quest

import (
	"bytes"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
)

const NormalStoryPacingModel = "normal-story-fixed-reward-v1"

// Quest IDs and paths bind the local pacing policy to current definitions.
// Source hashes are provenance only and do not freeze edited script bodies.
type NormalStoryPacingEntry struct {
	Quest            uint32 `json:"quest"`
	Path             string `json:"path"`
	SHA256           string `json:"sha256"`
	RewardExperience string `json:"reward_experience"`
	AwardPolicy      string `json:"award_policy"` // "fixed" or "none"
}

type NormalStoryPacing struct {
	Model                 string                                `json:"model"`
	IndexSHA256           string                                `json:"index_sha256"`
	ExperienceTableSHA256 string                                `json:"experience_table_sha256"`
	Combat                character.NormalCombatExperienceRules `json:"combat"`
	Entries               []NormalStoryPacingEntry              `json:"entries"`
	bound                 map[uint32]normalStoryReward
}

type normalStoryReward struct {
	reward uint32
	award  bool
}

func LoadNormalStoryPacing(path string, quests catalog.QuestCatalog, xp catalog.Progression) (*NormalStoryPacing, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var result NormalStoryPacing
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&result); err != nil {
		return nil, err
	}
	var trailing any
	if err = decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("ordinary story pacing must contain one JSON object")
	}
	if result.Model != NormalStoryPacingModel ||
		len(xp.Thresholds) < 99 {
		return nil, fmt.Errorf("ordinary story pacing model or experience table is invalid")
	}
	if err = result.Combat.Validate(); err != nil {
		return nil, err
	}
	result.bound = make(map[uint32]normalStoryReward, len(result.Entries))
	seen := make(map[uint32]bool, len(result.Entries))
	for _, entry := range result.Entries {
		reward, parseErr := strconv.ParseUint(entry.RewardExperience, 10, 64)
		if entry.Quest == 0 || entry.Quest >= 65535 || seen[entry.Quest] ||
			parseErr != nil || strconv.FormatUint(reward, 10) != entry.RewardExperience || reward > math.MaxUint32 ||
			(entry.AwardPolicy != "fixed" && entry.AwardPolicy != "none") ||
			(entry.AwardPolicy == "none" && reward != 0) {
			return nil, fmt.Errorf("ordinary story pacing quest %d has an invalid binding or reward", entry.Quest)
		}
		seen[entry.Quest] = true
		// A local override for a retired quest is inactive. New current quests
		// retain their own QST reward rather than inheriting an old ID policy.
		if _, exists := quests.Quests[entry.Quest]; !exists {
			continue
		}
		if _, err = quests.Definition(entry.Quest); err != nil {
			return nil, fmt.Errorf("ordinary story pacing quest %d: %w", entry.Quest, err)
		}
		result.bound[entry.Quest] = normalStoryReward{reward: uint32(reward), award: entry.AwardPolicy == "fixed"}
	}
	return &result, nil
}

func (r *NormalStoryPacing) WhitelistContains(id uint32) bool {
	if r == nil {
		return false
	}
	_, exists := r.bound[id]
	return exists
}

// ExperienceGain replaces a bound quest's EXP with its authored fixed reward.
// The reward is granted verbatim on top of the character's current total;
// extra experience earned elsewhere is never swallowed or replayed.
func (r *NormalStoryPacing) ExperienceGain(id uint32, base uint32) (uint32, error) {
	if r == nil {
		return base, nil
	}
	bound, selected := r.bound[id]
	if !selected {
		return base, nil
	}
	if !bound.award {
		return 0, nil
	}
	return bound.reward, nil
}

// A completed list, a skip operation, or login is not a fresh normal quest
// reward. Root must route ordinary pacing roles here instead of the old
// StoryRules 3145->5 floor; old EXP and SP remain untouched.
func (r *NormalStoryPacing) CompletedExperienceFloor(_ catalog.Progression, _ []uint32) (uint64, error) {
	return 0, nil
}
