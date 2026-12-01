package quest

import (
	"context"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
)

const RegisterAdventureEquipment = "adventure-equipment-registration-v1"

const AdventureGuideIntro uint16 = 21650
const AdventureGuideFinal uint16 = 21652
const AdventureGuideShoe uint32 = 100261068

func IsAdventureGuideQuest(id uint16) bool {
	return id >= AdventureGuideIntro && id <= AdventureGuideFinal
}

func (s *Service) AdventureGuideCompleted(ctx context.Context, role character.Character) (bool, error) {
	store, ok := s.Store.(interface {
		AccountQuestCompleted(context.Context, int64, uint16) (bool, error)
	})
	if !ok || s.Collection == nil {
		return false, nil
	}
	return store.AccountQuestCompleted(ctx, role.AccountID, AdventureGuideFinal)
}

// 当前 PVF 的 guide_quest_231 要求登记前一步奖励的装备。
// 仅开放已接入扣物和存档的引导目标；不能让其它未支持的登记任务被接受。
func AdventureCollectionObjective(d catalog.QuestDefinition) (uint32, bool) {
	if d.Kind != "[register adventure collection equip item]" || len(d.Pending) != 0 || len(d.ObjectiveCells) != 1 {
		return 0, false
	}
	t := d.ObjectiveCells[0]
	return uint32(t.Value), t.Type == 0 && t.Value > 0
}

func (s *Service) adventureEquipmentSupported(d catalog.QuestDefinition) bool {
	template, ok := AdventureCollectionObjective(d)
	if !ok {
		return true
	}
	if s.Collection == nil {
		return false
	}
	_, ok = s.Collection.RegisteredID(template)
	return ok
}
func (s *Service) collectionTarget(template uint32) uint32 {
	if s.Collection != nil {
		if id, ok := s.Collection.RegisteredID(template); ok {
			return id
		}
	}
	return template
}
