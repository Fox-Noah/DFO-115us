package main

import (
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/dungeon"
	"dfolan/internal/game/protocol"
	"fmt"
)

// Ordinary solo candidate, including source-validated quest mazes.
// The existing Select path retains quest ownership, level and source rules.
// Existing death/pickup/room/settlement handlers retain their own validation.
func (w *worldSession) validateEliteEntryProbe(r protocol.DungeonSelection) error {
	if w == nil || w.adventureElitePrepared == nil {
		return nil
	}
	fail := func(reason string) error {
		return fmt.Errorf("精锐助战尚未完成战斗接入；首房取证拒绝：%s", reason)
	}
	if w.eliteMoonChannel() {
		return fail("沉月湖须使用原有的单人征讨入口")
	}
	p := w.adventureElitePrepared
	if !w.ordinaryEliteSelectionVisible() || p.Owner != w.role.ID || p.Channel != w.channelType || p.Selected == ([3]int64{}) {
		return fail("准备身份或源频道不一致")
	}
	if w.eliteSourceSpecialChannel() {
		// Existing special entry authorization, team grammar and Select rules
		// must remain in charge; the ordinary candidate cannot replace them.
		return nil
	}
	if w.activeDungeon != nil || w.pendingTownArrival != nil {
		return fail("尚未完成回城或没有普通选图许可")
	}
	if r.Mode != 0 || w.dungeons == nil {
		return fail("此候选只支持普通单人战斗入口")
	}
	d, ok := w.dungeons.Dungeons[r.ID]
	if !ok || !w.eliteProbeDefinition(d) || dungeon.IsTrainingRoom(*w.dungeons, r.ID) {
		return fail("副本源不属于本阶段")
	}
	return nil
}
func (w *worldSession) eliteProbeDefinition(d catalog.DungeonDefinition) bool {
	return !d.Tutorial && d.Tower == nil && d.HellParty == nil &&
		(!d.Odyssey || (w.odyssey && character.OdysseyRole(w.role)))
}

// Entry owns team preparation. Later gameplay is owned by the actual handler;
// changing an internal preparation snapshot cannot reject a death or a pickup.
func (w *worldSession) eliteEntryProbeRequest(opcode uint16) error {
	if w == nil || !w.adventureEliteEntryProbeUsed || w.activeDungeon == nil || opcode != 2062 || w.eliteSourceSpecialChannel() {
		return nil
	}
	if !w.odyssey || !w.activeDungeon.Definition.Odyssey || !w.activeDungeon.Completed() || !w.activeDungeon.RoomCleared() {
		return fmt.Errorf("精锐直进需要当前奥德赛副本已经通关")
	}
	return nil
}

func (w *worldSession) validateEliteDirectMove(r protocol.DungeonDirectMove) error {
	if w.adventureElitePrepared == nil {
		return nil
	}
	if !w.adventureEliteEntryProbeUsed || w.activeDungeon == nil {
		return fmt.Errorf("精锐直进缺当前已接入副本")
	}
	if err := w.eliteEntryProbeRequest(2062); err != nil {
		return err
	}
	if w.dungeons == nil {
		return fmt.Errorf("精锐直进缺副本源")
	}
	d, ok := w.dungeons.Dungeons[r.ID]
	if !ok || !d.Odyssey || !w.eliteProbeDefinition(d) || dungeon.IsTrainingRoom(*w.dungeons, r.ID) {
		return fmt.Errorf("精锐直进目标不属于奥德赛普通单人源范围")
	}
	return nil
}
