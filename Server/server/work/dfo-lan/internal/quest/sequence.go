package quest

import (
	"context"
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/character"
	"encoding/json"
	"fmt"
	"strings"
)

func sequenceDefinition(d catalog.QuestDefinition) (uint32, string, bool) {
	ids, ok := dependentQuests(d)
	if !ok || reachSubtype(d) != 2 || len(ids) > 1024 {
		return 0, "", false
	}
	body, err := json.Marshal(ids)
	if err != nil {
		return 0, "", false
	}
	return uint32(len(ids)), fmt.Sprintf("%s%x", QuestSequencePrefix, sha256.Sum256(body)), true
}

func isSequence(model string) bool { return strings.HasPrefix(model, QuestSequencePrefix) }

// sequenceCellsIdentity 规范化 RewardModel 哈希输入，使二进制源与 script/ 文本源
// 产出同一身份（决策 3）。
//
// 只覆盖「类型 + 文本 + 引用 + 数值」：Type∈{3,6,8,10} 的 Value 在二进制里是字符串池
// 偏移、在文本源里恒为占位 0（Type 10 为原始池偏移），不属于源身份，一律清零；
// Type 0/2 的 Value 是真实数值载荷，保留。
func sequenceCellsIdentity(cells []pvf.Token) []pvf.Token {
	out := make([]pvf.Token, len(cells))
	copy(out, cells)
	for i := range out {
		switch out[i].Type {
		case 3, 6, 8, 10:
			out[i].Value = 0
		}
	}
	return out
}

func sequentialChildModel(model string) bool {
	switch model {
	case SingleClearMap, SingleMeetNPC, SingleReachRange, ReachNPC, SeekAndMeetNPC, SeekingItems, SingleHuntEnemy, SingleHuntMonster, CountedHuntEnemy:
		return true
	}
	return strings.HasPrefix(model, MultiMonsterHuntPrefix) || strings.HasPrefix(model, APCHuntPrefix) || strings.HasPrefix(model, PhysicalMonsterWildcardPrefix)
}

func (s *Service) sequencePlan(d catalog.QuestDefinition) (QuestSequencePlan, error) {
	_, model, ok := sequenceDefinition(d)
	if !ok || d.ID == 0 || d.ID >= 65535 {
		return QuestSequencePlan{}, fmt.Errorf("invalid source sequence")
	}
	p := QuestSequencePlan{Parent: uint16(d.ID), Model: model}
	ids, _ := dependentQuests(d)
	for _, id := range ids {
		child, sourceErr := s.Catalog.Definition(uint32(id))
		found := sourceErr == nil
		initial, progressModel, err := InitialProgress(child)
		if !found || mainQuest(child) != d.ID || err != nil || !sequentialChildModel(progressModel) || !rewardUsable(child) {
			return p, fmt.Errorf("sequence %d has unsupported or unowned child %d", d.ID, id)
		}
		body, err := json.Marshal(sequenceCellsIdentity(child.Script.Cells))
		if err != nil {
			return p, err
		}
		p.Steps = append(p.Steps, QuestSequenceStep{QuestAcceptance: QuestAcceptance{ID: id, Initial: initial, Model: progressModel}, RewardModel: fmt.Sprintf("sequence-step-source-v1:%x", sha256.Sum256(body))})
	}
	return p, nil
}

func (s *Service) refreshLocalSequences(ctx context.Context, role character.Character) error {
	states, err := s.Store.Quests(ctx, role.AccountID, role.ID)
	if err != nil {
		return err
	}
	for _, q := range states {
		if q.Status != "accepted" || !isSequence(q.ProgressModel) {
			continue
		}
		d, err := s.Catalog.Definition(uint32(q.ID))
		if err != nil {
			return err
		}
		plan, err := s.sequencePlan(d)
		if err != nil {
			return err
		}
		if err = s.Local.RefreshQuestSequence(ctx, role.AccountID, role.ID, plan); err != nil {
			return err
		}
	}
	return nil
}
