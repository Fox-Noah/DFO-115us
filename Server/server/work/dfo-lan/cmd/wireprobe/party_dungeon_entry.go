package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dfolan/internal/catalog"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"dfolan/internal/party"
)

type partyDungeonSelection struct {
	group               party.Party
	leader              party.Lease
	members             map[uint16]party.Lease
	peers               map[uint16]partyDungeonPeer
	opened              time.Time
	channel, town, area uint32
}

type partyDungeonPeer struct {
	inbox chan partyDungeonMessage
	// peer 保留活连接指针：进图时读 hub 里的最新 mode0/模式1 档案。
	// 之前在这里冻结 basic/addition 字节，CMD15 之后换的装扮在整场副本里都看不到。
	peer *lanPeer
}

type partyDungeonRun struct {
	cardPlayers [4]uint16
	cardOwners  [4]uint16
	// 全员翻牌汇总：N35 必须在一个结算帧里带上每个队员的牌位，客户端才画得出
	// 别人的牌（本仓旧实现只填触发者自己 seat，组队时「看不到队长的牌」）。
	// 该 run 指针在队长与队员之间共享（entry 时同一指针写入各自 worldSession），
	// 因此每个连接各自结算时按 seat 冻结自己的牌位，最后某一次结算读出全员汇总。
	cardRewards [4][]protocol.CardReward
	cardFrozen  [4]bool
	combat      partyDungeonCombat
	selection   *partyDungeonSelection
	request     protocol.DungeonSelection
	maze        catalog.DungeonMaze
	seed        uint32
	entities    *dungeon.SharedEntities
	// basisLevel 是队长开本时的角色等级。队员各自用 w.level 生成 NOTI29
	// 会让同一房间里两端看到不同等级的怪（实测 1 级 vs 7 级），技能命中
	// 与死亡同步都按各自的怪物实例算。全队统一按队长等级生成。
	basisLevel byte
}

type partyDungeonSettlement struct {
	old       *partyDungeonRun
	next      *partyDungeonRun
	selection *partyDungeonSelection
	request   protocol.SettlementExit
}

type partyDungeonMessage struct {
	selection      *partyDungeonSelection
	run            *partyDungeonRun
	settlement     *partyDungeonSettlement
	validate       *partyDungeonValidation
	closeSelection bool
}

type partyDungeonValidation struct {
	request protocol.DungeonSelection
	maze    catalog.DungeonMaze
	replies chan partyDungeonValidationReply
}

type partyDungeonValidationReply struct {
	actor uint16
	err   error
}

func (client *gameConnection) gatherPartyDungeonSelection() (*partyDungeonSelection, error) {
	if client.partyLease.Generation == 0 {
		return nil, nil
	}
	group, leases := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || len(group.Members) < 2 {
		return nil, nil
	}
	if group.Leader != client.partyLease.Actor {
		return nil, fmt.Errorf("only the party leader can open dungeon selection")
	}
	w := client.worldState
	if w.peer == nil || w.inTutorial || w.channelWorldIsolated || w.service == nil {
		return nil, fmt.Errorf("party selection requires a public dungeon gate")
	}
	pos := w.state.Position
	area, ok := w.service.Catalog.Areas[catalog.AreaKey(pos.Town, pos.Area)]
	if !ok || area.Kind != "[dungeon gate]" {
		return nil, fmt.Errorf("party selection requires the source dungeon gate")
	}
	if client.udpReport != nil {
		coord, err := client.partyUDP.Coordination(client.partyLease)
		if err != nil || coord.Final == nil {
			return nil, fmt.Errorf("party network is not ready")
		}
	}
	selection := &partyDungeonSelection{
		group: *group, leader: client.partyLease, opened: time.Now(),
		members: make(map[uint16]party.Lease), peers: make(map[uint16]partyDungeonPeer),
	}
	client.hub.mu.Lock()
	defer client.hub.mu.Unlock()
	if !w.peer.placed || w.peer.private {
		return nil, fmt.Errorf("party leader is not in a public area")
	}
	selection.channel, selection.town, selection.area = w.peer.channel, w.peer.town, w.peer.area
	for _, lease := range leases {
		for peer := range client.hub.peers {
			if peer.actorID == lease.Actor && (peer == w.peer || visible(w.peer, peer)) && peer.partyDungeonInbox != nil {
				selection.members[lease.Actor] = lease
				selection.peers[lease.Actor] = partyDungeonPeer{inbox: peer.partyDungeonInbox, peer: peer}
				break
			}
		}
	}
	if len(selection.members) != len(group.Members) {
		return nil, fmt.Errorf("party members must gather at the same gate")
	}
	return selection, nil
}

func (s *partyDungeonSelection) publish(message partyDungeonMessage) error {
	return s.publishExcept(s.leader.Actor, message)
}

func (s *partyDungeonSelection) publishExcept(actor uint16, message partyDungeonMessage) error {
	if s == nil {
		return fmt.Errorf("party selection is unavailable")
	}
	for _, target := range s.group.Seats {
		if target == 0 || target == actor {
			continue
		}
		peer, ok := s.peers[target]
		if !ok || peer.inbox == nil {
			return fmt.Errorf("party member %d has no dungeon delivery channel", target)
		}
		select {
		case peer.inbox <- message:
		default:
			return fmt.Errorf("party member %d has a pending dungeon delivery", target)
		}
	}
	return nil
}

func (s *partyDungeonSelection) validateMembers(actor uint16, request protocol.DungeonSelection, maze catalog.DungeonMaze) error {
	if s == nil {
		return fmt.Errorf("party selection is unavailable")
	}
	validation := &partyDungeonValidation{
		request: request,
		maze:    maze,
		replies: make(chan partyDungeonValidationReply, len(s.group.Members)-1),
	}
	expected := 0
	for _, target := range s.group.Seats {
		if target == 0 || target == actor {
			continue
		}
		peer, ok := s.peers[target]
		if !ok || peer.inbox == nil {
			return fmt.Errorf("party member %d has no dungeon validation channel", target)
		}
		select {
		case peer.inbox <- partyDungeonMessage{selection: s, validate: validation}:
			expected++
		default:
			return fmt.Errorf("party member %d has a pending dungeon delivery", target)
		}
	}
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for range expected {
		select {
		case reply := <-validation.replies:
			if reply.err != nil {
				return fmt.Errorf("party member %d cannot enter this dungeon: %w", reply.actor, reply.err)
			}
		case <-timer.C:
			return fmt.Errorf("party members did not finish dungeon entry validation")
		}
	}
	return nil
}

func (client *gameConnection) partySelectionCurrent(s *partyDungeonSelection) bool {
	if s == nil || time.Since(s.opened) > 5*time.Minute || s.members[client.partyLease.Actor] != client.partyLease {
		return false
	}
	group, leases := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.ID != s.group.ID || s.members[group.Leader].Generation == 0 {
		return false
	}
	for _, lease := range leases {
		if s.members[lease.Actor] != lease {
			return false
		}
	}
	return true
}

func (client *gameConnection) partyMembershipCurrent(s *partyDungeonSelection) bool {
	if client == nil || client.partyHub == nil || client.partyLease.Generation == 0 || s == nil || s.members[client.partyLease.Actor] != client.partyLease {
		return false
	}
	group, leases := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.ID != s.group.ID {
		return false
	}
	for _, lease := range leases {
		if lease == client.partyLease {
			return true
		}
	}
	return false
}

func (client *gameConnection) refreshedPartyDungeonSelection(s *partyDungeonSelection, group *party.Party, leases []party.Lease) (*partyDungeonSelection, error) {
	if s == nil || group == nil || group.ID != s.group.ID {
		return nil, fmt.Errorf("party dungeon selection is no longer active")
	}
	selection := *s
	selection.group = *group
	selection.opened = time.Now()
	selection.leader = party.Lease{}
	selection.members = make(map[uint16]party.Lease, len(leases))
	selection.peers = make(map[uint16]partyDungeonPeer, len(leases))
	for _, lease := range leases {
		if s.members[lease.Actor] != lease {
			continue
		}
		peer, ok := s.peers[lease.Actor]
		if !ok {
			continue
		}
		selection.members[lease.Actor] = lease
		selection.peers[lease.Actor] = peer
		if lease.Actor == group.Leader {
			selection.leader = lease
		}
	}
	if selection.leader.Generation == 0 || len(selection.members) != len(group.Members) {
		return nil, fmt.Errorf("current party members do not all belong to this dungeon run")
	}
	return &selection, nil
}

// Match dfo115-server's selection handshake: announce the leader seat and
// the recipient's UDP endpoint before opening the selection screen.
func (client *gameConnection) partySelectionHost(s *partyDungeonSelection) outboundPacket {
	slot := partyLeaderSeat(s.group)
	body := protocol.PartyUdpHost115(slot)
	if client.partyUDP != nil {
		if ip, port, ok := client.partyUDP.PeerEndpoint(client.partyLease, s.group.Leader); ok {
			if v4 := ip.To4(); v4 != nil {
				body = protocol.PartyUdpHost115At(slot, [4]byte(v4), port)
			}
		}
	}
	return outboundPacket{"party_selection_udp_host", 0, protocol.NotiUdpHost, body}
}

func (client *gameConnection) preparePartyDungeon(body []byte) (*dungeon.Session, []outboundPacket, *partyDungeonRun, error) {
	if client.partyLease.Generation == 0 {
		sess, plan, err := client.worldState.selectDungeon(body)
		return sess, plan, nil, err
	}
	group, _ := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || len(group.Members) < 2 {
		localBody := append([]byte(nil), body...)
		if selection := client.partyDungeonSelection; selection != nil && client.worldState.selectingDungeon {
			request, decodeErr := protocol.DecodeDungeonSelection(body)
			if decodeErr != nil {
				return nil, nil, nil, decodeErr
			}
			if request.Party != 65535 && request.Party != selection.group.ID {
				return nil, nil, nil, fmt.Errorf("wrong party in dungeon selection")
			}
			localBody[9], localBody[10] = 0xff, 0xff
			client.partyDungeonSelection = nil
		}
		sess, plan, err := client.worldState.selectDungeon(localBody)
		return sess, plan, nil, err
	}
	w, selection := client.worldState, client.partyDungeonSelection
	if !w.selectingDungeon || !client.partySelectionCurrent(selection) {
		return nil, nil, nil, fmt.Errorf("party dungeon selection is no longer valid")
	}
	group, leases := client.partyHub.NetworkGroup(client.partyLease)
	if group == nil || group.Leader != client.partyLease.Actor {
		return nil, nil, nil, fmt.Errorf("only the current party leader can start the dungeon")
	}
	selection, err := client.refreshedPartyDungeonSelection(selection, group, leases)
	if err != nil {
		return nil, nil, nil, err
	}
	req, err := protocol.DecodeDungeonSelection(body)
	if err != nil {
		return nil, nil, nil, err
	}
	def, ok := w.dungeons.Dungeons[req.ID]
	if !ok {
		return nil, nil, nil, fmt.Errorf("dungeon %d absent from source catalog", req.ID)
	}
	_, arrival := w.townArrivalScenes[req.ID]
	if req.Party != 65535 && req.Party != group.ID {
		return nil, nil, nil, fmt.Errorf("wrong party in dungeon selection")
	}
	// WorldEquipment marks ordinary/story dungeons that use the shared world-loot
	// rules. It is not a solo-only entry mode, so keep those dungeons on the
	// ordinary party path; tutorial, tower, Odyssey, and arrival scenes retain
	// their content-specific entry flows.
	if arrival || def.Tutorial || def.Tower != nil || def.Odyssey ||
		req.Mode != 0 || req.Extra != 0 || dungeon.IsTrainingRoom(*w.dungeons, req.ID) {
		// Keep content-specific entry paths available to the character. Its
		// co-located party members leave the shared selection instead of being
		// stranded in a modal while this character enters an independent mode.
		localBody := append([]byte(nil), body...)
		localBody[9], localBody[10] = 0xff, 0xff
		sess, plan, err := w.selectDungeon(localBody)
		if err != nil {
			return nil, nil, nil, err
		}
		client.pendingPartySelectionClose = selection
		client.partyDungeonSelection = nil
		return sess, plan, nil, nil
	}
	req.Party = 65535
	sess, plan, err := w.prepareDungeonEntry(req)
	if err != nil {
		return nil, nil, nil, err
	}
	if sess.Tournament != nil || sess.HellParty != nil || sess.RaidManaged {
		return nil, nil, nil, fmt.Errorf("dungeon %d does not support ordinary party entry", req.ID)
	}
	if err := selection.validateMembers(client.partyLease.Actor, req, sess.Maze); err != nil {
		return nil, nil, nil, err
	}
	run := &partyDungeonRun{selection: selection, request: req, maze: sess.Maze, seed: w.lastDungeonEntrySeed, entities: dungeon.NewSharedEntities(sess), basisLevel: w.level}
	sess.SharedEntities = run.entities
	plan, err = client.partyDungeonEntryPackets(run, plan, true)
	return sess, plan, run, err
}

func (client *gameConnection) partyDungeonEntryPackets(run *partyDungeonRun, plan []outboundPacket, leader bool) ([]outboundPacket, error) {
	self := client.partyLease.Actor
	presence := make([]outboundPacket, 0, 12)
	for _, actor := range run.selection.group.Seats {
		if actor == 0 || actor == self {
			continue
		}
		peer := run.selection.peers[actor]
		info, addition := client.hub.presenceOf(peer.peer)
		if !validPartyDungeonProfile(info, 0, actor) {
			return nil, fmt.Errorf("party member %d has no valid basic profile", actor)
		}
		presence = append(presence, outboundPacket{"party_dungeon_peer_basic", 0, 2, info})
		if validPartyDungeonProfile(addition, 1, actor) {
			presence = append(presence, outboundPacket{"party_dungeon_peer_addition", 0, 2, addition})
		}
	}
	// NOTI26 dispatches the host-seat event immediately. Register the other
	// actors first so the follower already has the host's profile.
	presence = append(presence, outboundPacket{"party_dungeon_udp_host", 0, protocol.NotiUdpHost,
		protocol.PartyUdpHost115(partyLeaderSeat(run.selection.group))})
	for _, actor := range run.selection.group.Seats {
		if actor == 0 {
			continue
		}
		body, err := protocol.UserState(actor, protocol.UserStateDungeon)
		if err != nil {
			return nil, err
		}
		presence = append(presence, outboundPacket{"party_dungeon_peer_state", 0, 3, body})
	}
	result := make([]outboundPacket, 0, len(plan)+len(presence))
	for _, packet := range plan {
		if packet.Name == "solo_party_initialized" || (packet.Kind == 0 && packet.ID == protocol.NotiUdpHost) || (!leader && packet.Kind == 1 && packet.ID == 16) {
			continue
		}
		if packet.Kind == 0 && packet.ID == 28 {
			result = append(result, presence...)
			presence = nil
		}
		result = append(result, packet)
	}
	if len(presence) != 0 {
		return nil, fmt.Errorf("party dungeon entry has no dungeon information frame")
	}
	return result, nil
}

func partyLeaderSeat(group party.Party) byte {
	for seat, actor := range group.Seats {
		if actor == group.Leader {
			return byte(seat)
		}
	}
	return 0
}

func validPartyDungeonProfile(body []byte, mode byte, actor uint16) bool {
	// NOTI2 has a shared five-byte prefix, then 160 (basic) or 250 (addition) fixed bytes.
	offset := 165
	if mode == 1 {
		offset = 255
	}
	return len(body) >= offset+2 && body[0] == mode &&
		binary.LittleEndian.Uint16(body[1:]) == 1 && binary.LittleEndian.Uint16(body[offset:]) == actor
}

func (client *gameConnection) receivePartyDungeon(message partyDungeonMessage) error {
	w := client.worldState
	if message.validate != nil {
		err := client.validatePartyDungeonMember(message.selection, message.validate.request, message.validate.maze)
		select {
		case message.validate.replies <- partyDungeonValidationReply{actor: client.partyLease.Actor, err: err}:
		default:
		}
		return nil
	}
	if message.settlement != nil {
		if w == nil || w.activeDungeon == nil || message.settlement.old == nil ||
			w.partyCombatRun != message.settlement.old ||
			w.activeDungeon.SharedEntities != message.settlement.old.entities ||
			!client.partyMembershipCurrent(message.settlement.selection) {
			return nil
		}
		client.pendingPartySettlement = message.settlement
		return client.processPendingPartySettlement()
	}
	if message.closeSelection {
		if w == nil || w.activeDungeon != nil || client.partyDungeonSelection == nil ||
			client.partyDungeonSelection.group.ID != message.selection.group.ID || !client.partyMembershipCurrent(message.selection) {
			return nil
		}
		// Party followers stay in town while the leader chooses a dungeon. A
		// follower that never opened the selection UI only needs its pending
		// selection cleared; sending the solo return sequence would be invalid.
		if !w.selectingDungeon {
			client.partyDungeonSelection = nil
			client.event(map[string]any{"kind": "party_dungeon_selection_closed", "party_id": message.selection.group.ID, "character_id": w.role.ID, "reason": "leader ended selection"})
			return nil
		}
		plan, err := w.returnFromDungeonSelection(nil)
		if err != nil {
			return err
		}
		if err := client.sendPlan(plan, client.logWorldResponseBody); err != nil {
			return err
		}
		w.selectingDungeon = false
		w.approvedDungeonGate = 0
		client.lastPartySelectionReturn = time.Now()
		client.partyDungeonSelection = nil
		if err := w.announceSelf(client.event); err != nil {
			client.event(map[string]any{"kind": "area_presence_error", "character_id": w.role.ID, "error": err.Error()})
		}
		client.event(map[string]any{"kind": "party_dungeon_selection_closed", "party_id": message.selection.group.ID, "character_id": w.role.ID})
		return nil
	}
	if w == nil || w.activeDungeon != nil {
		return nil
	}
	if message.run == nil {
		if !client.partySelectionCurrent(message.selection) {
			return nil
		}
	} else if !client.partyMembershipCurrent(message.selection) {
		return nil
	}
	if message.run == nil {
		if w.selectingDungeon || !client.atPartyDungeonGate(message.selection) {
			return nil
		}
		plan := []outboundPacket{
			client.partySelectionHost(message.selection),
			{"party_selection_open", 0, 27, protocol.EnterDungeonSelection()},
		}
		if err := client.sendPlanBatched(plan, client.logWorldResponseBody); err != nil {
			return err
		}
		client.partyDungeonSelection = message.selection
		w.selectingDungeon = true
		client.event(map[string]any{"kind": "party_selection_opened", "party_id": message.selection.group.ID, "character_id": w.role.ID})
		return nil
	}
	if !w.selectingDungeon || client.partyDungeonSelection == nil || client.partyDungeonSelection.group.ID != message.selection.group.ID ||
		!client.partyMembershipCurrent(message.selection) || !client.atPartyDungeonGate(message.selection) {
		return nil
	}
	run := message.run
	w.partyEntry = run
	// 队员必须按队长开本时的等级生成怪物，否则每次进本两端 NOTI29
	// 的怪物等级不同（实测 1 级 vs 7 级），同一实体的技能命中与死亡
	// 会在两个客户端上落在不同血量/等级的怪物身上。
	ownLevel := w.level
	if run.basisLevel > 0 {
		w.level = run.basisLevel
	}
	sess, plan, err := w.prepareDungeonEntry(run.request)
	w.level = ownLevel
	w.partyEntry = nil
	if err != nil {
		return err
	}
	plan, err = client.partyDungeonEntryPackets(run, plan, false)
	if err != nil {
		return err
	}
	if err := client.sendPlan(plan, client.logWorldResponseBody); err != nil {
		return err
	}
	w.leaveScene(run.selection.group.Seats[:]...)
	w.activeDungeon = sess
	w.partyCombatRun, w.partyCombatCursor, w.partyRoomRevision = run, 0, 0
	w.storyContinuation = nil
	w.deathSent = map[uint16]bool{}
	w.drops = nil
	w.resetCards()
	w.completionSent = false
	w.completionErr = nil
	w.resultSent = false
	w.selectingDungeon = false
	w.approvedDungeonGate = 0
	client.partyDungeonSelection = nil
	client.event(map[string]any{"kind": "party_dungeon_entered", "party_id": run.selection.group.ID, "dungeon": run.request.ID, "character_id": w.role.ID})
	return nil
}

func (client *gameConnection) validatePartyDungeonMember(selection *partyDungeonSelection, request protocol.DungeonSelection, maze catalog.DungeonMaze) error {
	if client == nil {
		return fmt.Errorf("party member session is unavailable")
	}
	w := client.worldState
	if w == nil || selection == nil || client.partyHub == nil || w.dungeons == nil || w.activeDungeon != nil ||
		!w.selectingDungeon || client.partyDungeonSelection == nil ||
		client.partyDungeonSelection.group.ID != selection.group.ID ||
		!client.partySelectionCurrent(client.partyDungeonSelection) || !client.partyMembershipCurrent(selection) ||
		w.state.Position.Town != selection.town || w.state.Position.Area != selection.area || !client.atPartyDungeonGate(selection) {
		return fmt.Errorf("party selection or gate is no longer current")
	}
	if request.Mode != 0 || request.Extra != 0 || dungeon.IsTrainingRoom(*w.dungeons, request.ID) {
		return fmt.Errorf("dungeon mode is not available for ordinary party entry")
	}
	definition, ok := w.dungeons.Dungeons[request.ID]
	if !ok || definition.Tutorial || definition.Tower != nil || definition.Odyssey {
		return fmt.Errorf("dungeon is not available for ordinary party entry")
	}
	if err := w.validateEliteEntryProbe(request); err != nil {
		return err
	}
	request.Party = 65535
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	accepted, err := w.acceptedQuestIDs(ctx)
	if err != nil {
		return err
	}
	session, err := dungeon.SelectMaze(*w.dungeons, request, w.level, accepted, maze)
	if err != nil {
		return err
	}
	if session.Tournament != nil || session.HellParty != nil || session.RaidManaged {
		return fmt.Errorf("dungeon mode does not support ordinary party entry")
	}
	if w.fatigue != nil && !session.Definition.NoFatigue && w.fatigue.EnterCostFor(session.Definition.ID) > 0 {
		state, err := w.fatigue.State(ctx, w.account, w.role.ID, time.Now())
		if err != nil {
			return err
		}
		if state.Used >= state.Limit {
			return fmt.Errorf("fatigue exhausted")
		}
	}
	return nil
}

func (client *gameConnection) atPartyDungeonGate(selection *partyDungeonSelection) bool {
	peer := client.worldState.peer
	if peer == nil {
		return false
	}
	client.hub.mu.Lock()
	defer client.hub.mu.Unlock()
	return peer.placed && !peer.private && peer.channel == selection.channel &&
		peer.town == selection.town && peer.area == selection.area
}
