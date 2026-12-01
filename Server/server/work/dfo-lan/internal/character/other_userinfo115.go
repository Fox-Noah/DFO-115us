package character

import (
	"dfolan/internal/game/protocol"
	"encoding/json"
)

func (s *Service) OtherUserInfo115(role Character, wireContext [2]byte) ([]byte, error) {
	snapshot, err := s.TagCharacterSnapshot(role)
	if err != nil {
		return nil, err
	}
	return s.otherUserInfo115(role, wireContext, snapshot)
}

func (s *Service) otherUserInfo115(role Character, wireContext [2]byte, snapshot protocol.TagCharacter) ([]byte, error) {
	var state State
	if err := json.Unmarshal(role.State, &state); err != nil {
		return nil, err
	}
	fame, err := s.EquipmentFame(role.State)
	if err != nil {
		return nil, err
	}
	view := protocol.OtherUserInfo115{
		ActorServerID: role.WireID, Context: wireContext,
		Experience: state.Experience, Stats: snapshot.Stats,
		Worn: snapshot.Worn, ExpandEquipFlags: snapshot.ExpandEquipFlags, Fame: fame,
	}
	for tree := range view.SkillTrees {
		known, err := s.knownSkills(role, state, tree)
		if err != nil {
			return nil, err
		}
		for _, id := range skillOrder(state, known) {
			view.SkillTrees[tree] = append(view.SkillTrees[tree], protocol.EntrySkill{ID: uint16(id), Level: known[uint16(id)]})
		}
	}
	return protocol.OtherUserInfoReply115(view)
}
