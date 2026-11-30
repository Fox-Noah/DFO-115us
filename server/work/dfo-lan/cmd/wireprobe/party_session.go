package main

func (client *gameConnection) bindPartyLease() error {
	if client.partyHub == nil || client.worldState == nil {
		return nil
	}
	client.releasePartyLease()
	client.partyDungeonSelection = nil
	client.pendingPartySelectionClose = nil
	client.pendingPartySettlement = nil
	role := client.worldState.role
	lease, err := client.partyHub.Bind(client.characters.ChannelContext, role.WireID, role.ID, role.Name)
	if err != nil {
		return err
	}
	client.partyLease = lease
	client.partyNetworkChanges, err = client.partyHub.Watch(lease)
	if err != nil {
		client.releasePartyLease()
		return err
	}
	if err := client.registerPartyEndpoint(); err != nil {
		client.releasePartyLease()
		return err
	}
	return nil
}

func (client *gameConnection) releasePartyLease() {
	if client.partyLease.Generation == 0 {
		return
	}
	_, remaining := client.partyHub.Unbind(client.partyLease)
	if client.partyUDP != nil {
		client.partyUDP.Remove(client.partyLease)
	}
	if remaining != nil && client.worldState != nil && client.worldState.peer != nil {
		if err := client.sendPartyRoster(remaining); err != nil {
			client.event(map[string]any{"kind": "party_roster_error", "error": err.Error()})
		}
	}
	client.partyLease.Generation = 0
	client.partyNetworkChanges = nil
	client.partyNetworkGroup = 0
	client.partyNetworkSeats = [4]uint16{}
	client.partyNetworkNotices = nil
}
