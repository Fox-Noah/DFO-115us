package main

import (
	"context"
	"dfolan/internal/database"
	"dfolan/internal/game/protocol"
	"fmt"
	"time"
)

func (client *gameConnection) inspectPlayer(ctx context.Context, actor uint16) (database.Character, [2]byte, error) {
	var identity [2]byte
	w := client.worldState
	if client.hub == nil || w == nil || w.peer == nil || w.store == nil || client.selectedCharacterID == 0 || w.role.ID != client.selectedCharacterID || w.role.AccountID != w.account || w.peer.roleID != w.role.ID {
		return database.Character{}, identity, fmt.Errorf("player inspection has no selected online identity")
	}
	var roleID int64
	client.hub.mu.Lock()
	if _, joined := client.hub.peers[w.peer]; joined {
		for p := range client.hub.peers {
			// Profile queries also address raid roster members outside the current
			// scene. Placement and room visibility only govern scene interactions.
			if p != w.peer && p.actorID != w.peer.actorID && p.actorID == actor && p.channel == w.peer.channel && len(p.info) >= 5 && p.info[0] == 0 && p.info[1] == 1 && p.info[2] == 0 {
				roleID, identity = p.roleID, [2]byte{p.info[3], p.info[4]}
				break
			}
		}
	}
	client.hub.mu.Unlock()
	if roleID <= 0 {
		return database.Character{}, identity, fmt.Errorf("inspected player has no live identity in the current channel")
	}
	role, err := w.store.AdminCharacter(ctx, roleID)
	if err != nil {
		return database.Character{}, identity, err
	}
	role.WireID = actor
	return role, identity, nil
}

func (client *gameConnection) dispatchPlayerInspect(q *clientRequest) dispatchAction {
	if q.frame.Type != 1 || q.frame.ID != 8 || !client.bootstrapped || client.characters == nil {
		return dispatchNext
	}
	actor, mode, err := protocol.DecodeUserInfoRequest(q.plaintext)
	if err != nil || mode != 3 {
		return dispatchNext
	}
	if !q.verified {
		return dispatchHandled
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	role, identity, err := client.inspectPlayer(ctx, actor)
	if err != nil {
		client.event(map[string]any{"kind": "player_inspect_rejected", "target_actor": actor, "error": err.Error()})
		return dispatchNext
	}
	payload, err := client.characters.OtherUserInfo115(role, identity)
	if err != nil {
		client.event(map[string]any{"kind": "player_inspect_rejected", "target_actor": actor, "error": err.Error()})
		return dispatchHandled
	}
	if client.output.send(0, 2, payload) != nil {
		return dispatchClose
	}
	client.event(map[string]any{"kind": "player_inspect_sent", "target_actor": actor, "character_id": role.ID, "attempt": "1/3"})
	return dispatchHandled
}

func (client *gameConnection) handleAdventureQuery(ctx context.Context, p []byte) ([]byte, bool, error) {
	req, err := protocol.DecodeAdventureRequest(p)
	if err != nil {
		return nil, false, err
	}
	w := client.worldState
	if w == nil {
		return nil, false, fmt.Errorf("adventure query has no selected character")
	}
	if req.Target == w.role.WireID {
		payload, err := w.handleAdventure(ctx, client.selectedCharacterID, p)
		return payload, true, err
	}
	role, identity, err := client.inspectPlayer(ctx, req.Target)
	if err != nil {
		return nil, false, err
	}
	profile, err := w.store.LoadAdventureReadOnly(ctx, role.AccountID, role.ID)
	if err != nil {
		return nil, false, err
	}
	roles, err := w.store.Characters(ctx, role.AccountID)
	if err != nil {
		return nil, false, err
	}
	info, err := w.adventureInfoForRoles(profile, roles, identity)
	if err != nil {
		return nil, false, err
	}
	payload, err := protocol.AdventureResponse(req, identity[0], uint32(identity[1]), info)
	return payload, false, err
}
