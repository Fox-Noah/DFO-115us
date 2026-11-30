package main

import (
	"net"

	"dfolan/internal/game/protocol"
)

func (client *gameConnection) registerPartyEndpoint() error {
	if client.partyUDP == nil || client.udpReport == nil || client.partyLease.Generation == 0 {
		return nil
	}
	host, _, err := net.SplitHostPort(client.peer)
	if err != nil {
		return err
	}
	return client.partyUDP.RegisterFrom(client.partyLease, *client.udpReport, client.loginRoutingKey, net.ParseIP(host))
}

func (client *gameConnection) dispatchPartyEndpoint(request *clientRequest) dispatchAction {
	if client.partyUDP == nil || !client.bootstrapped || !request.verified || request.frame.Type != 1 || request.frame.ID != 2 {
		return dispatchNext
	}
	report, err := protocol.DecodeClientUDPEndpoint115(request.plaintext)
	if err != nil {
		client.event(map[string]any{"kind": "party_udp_report_rejected", "error": err.Error()})
		return dispatchNext
	}
	client.udpReport = &report
	if err = client.registerPartyEndpoint(); err != nil {
		client.event(map[string]any{"kind": "party_udp_report_rejected", "error": err.Error()})
		return dispatchNext
	}
	if group, ok := client.partyHub.Of(client.partyLease); ok && len(group.Members) > 1 {
		if err := client.sendPartyRoster(group); err != nil {
			client.event(map[string]any{"kind": "party_roster_error", "error": err.Error()})
		}
	}
	return dispatchNext
}

func (client *gameConnection) dispatchPartyConnectionCheck(request *clientRequest) dispatchAction {
	if client.partyUDP == nil || !client.bootstrapped || !request.verified ||
		request.frame.Type != 1 || request.frame.ID != 2116 || client.partyLease.Generation == 0 {
		return dispatchNext
	}
	group, ok := client.partyHub.Of(client.partyLease)
	if !ok || len(group.Members) < 2 {
		return dispatchNext
	}
	report, err := protocol.DecodePartyConnectionCheck115(request.plaintext)
	if err == nil {
		self := int(report.Slot) < len(group.Seats) && group.Seats[report.Slot] == client.partyLease.Actor
		switch {
		case report.Mode == 0 && report.Mask == 4 && self:
			err = client.partyUDP.BeginCheck(client.partyLease)
		case report.Mode == 1 && !(report.Mask == 4 && self):
			err = client.partyUDP.Receipt(client.partyLease, report.Slot, report.Mask)
		}
	}
	if err != nil {
		client.event(map[string]any{"kind": "party_connection_check_refused", "error": err.Error()})
		return dispatchHandled
	}
	if err := client.sendPartyCoordination(); err != nil {
		return dispatchClose
	}
	return dispatchHandled
}

func (client *gameConnection) sendPartyCoordination() error {
	group, ok := client.partyHub.Of(client.partyLease)
	if !ok || len(group.Members) < 2 {
		client.partyNetworkGroup = 0
		client.partyNetworkNotices = nil
		return nil
	}
	if client.partyNetworkGroup != group.ID || client.partyNetworkSeats != group.Seats {
		client.partyNetworkGroup = group.ID
		client.partyNetworkSeats = group.Seats
		client.partyNetworkNotices = make(map[string]struct{})
	}
	coord, err := client.partyUDP.Coordination(client.partyLease)
	if err != nil {
		return nil
	}
	send := func(id uint16, body []byte) error {
		if len(body) == 0 {
			return nil
		}
		key := string(rune(id)) + string(body)
		if _, exists := client.partyNetworkNotices[key]; exists {
			return nil
		}
		if err := client.output.send(0, id, body); err != nil {
			return err
		}
		client.partyNetworkNotices[key] = struct{}{}
		return nil
	}
	for _, body := range coord.Updates {
		if err := send(protocol.NotiPartyConnectionUpdate, body); err != nil {
			return err
		}
	}
	return send(protocol.NotiPartyConnectionFinal, coord.Final)
}
