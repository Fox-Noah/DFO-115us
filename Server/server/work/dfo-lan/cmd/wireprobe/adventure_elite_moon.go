package main

// Bind only the existing PVF-backed Moon solo executor. Do not open every
// semi-raid/panel/isolated channel, or replace its native one-player roster.
func (w *worldSession) eliteMoonChannel() bool {
	if w == nil || w.moonConfig == nil || w.eliteChannelDirectory == nil ||
		w.channelType != w.moonConfig.Channel || w.moonConfig.SourceRewards.Source == "" {
		return false
	}
	a, ok := w.eliteChannelDirectory.Attributes(w.channelType)
	return ok && a.Type == w.channelType && a.IsSemiRaid && !a.IsRaid &&
		!a.IsLegion && !a.IsPreRaid && a.GuideDungeon != 0 &&
		a.SlotDungeon == a.GuideDungeon && a.Panel != ""
}

// Record the existing solo executor's bound entry state.
func (w *worldSession) markEliteMoonEntry() {
	if !w.eliteMoonChannel() || w.adventureElitePrepared == nil {
		return
	}
	p := w.adventureElitePrepared
	if w.moon.owner == nil || w.activeDungeon == nil || w.activeDungeon != w.moon.owner.Session() ||
		w.role.WireID == 0 || w.role.WireID == 65535 ||
		p.Owner != w.role.ID || p.Channel != w.channelType || p.Settings != w.adventureEliteSnapshot ||
		p.Selected == ([3]int64{}) || !w.ordinaryEliteSelectionVisible() {
		return
	}
	w.adventureEliteEntryProbeUsed = true
	w.adventureEliteEntrySerial++
}
