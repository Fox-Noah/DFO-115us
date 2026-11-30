package main

import (
	"context"
	"net"
	"time"

	"dfolan/internal/account"
	"dfolan/internal/returnsys"
)

const (
	loginAccountMax  = 32
	loginNameMin     = 20
	loginTicketChars = account.TicketBytes * 2
)

func loginAccountName(plain []byte) (name string, tokenLen uint32, ok bool) {
	if len(plain) < loginNameMin {
		return "", 0, false
	}
	n := uint32(plain[0]) | uint32(plain[1])<<8 | uint32(plain[2])<<16 | uint32(plain[3])<<24
	if n < 1 || n > loginAccountMax || int(4+n)+4 > len(plain) {
		return "", 0, false
	}
	for _, b := range plain[4 : 4+n] {
		// 账号名限定可打印 ASCII：空格、NUL、任何高位字节都不认。
		if b < 0x21 || b > 0x7e {
			return "", 0, false
		}
	}
	tokenLen = uint32(plain[4+n]) | uint32(plain[5+n])<<8 | uint32(plain[6+n])<<16 | uint32(plain[7+n])<<24
	if int(8+n)+int(tokenLen) > len(plain) {
		return "", 0, false
	}
	return string(plain[4 : 4+n]), tokenLen, true
}

// loginAccountTicket 在 loginAccountName 的同一份解析上取出第二个字段。
// 长度不是 loginTicketChars 时 ok=false：占位串以外的长度说明它不是这套票据。
func loginAccountTicket(plain []byte) (name, ticket string, ok bool) {
	name, tokenLen, ok := loginAccountName(plain)
	if !ok || int(tokenLen) != loginTicketChars {
		return "", "", false
	}
	start := 8 + len(name)
	return name, string(plain[start : start+loginTicketChars]), true
}

func (client *gameConnection) accountID() int64 {
	if client.loginAccountID != 0 {
		return client.loginAccountID
	}
	return client.developmentAccount
}

func (client *gameConnection) accountReturnSystem() *returnsys.Service {
	if client.config.AccountAuth {
		return client.loginReturnSystem
	}
	return client.returnSystemService
}

func (client *gameConnection) authenticateLogin(request *clientRequest) dispatchAction {
	if !client.config.AccountAuth {
		return dispatchNext
	}
	if request.frame.Type == 1 && request.frame.ID == 1554 && client.loginAccountID == 0 {
		// The native 115 login sequence asks for the survival-rank precheck before
		// sending the ticket-bearing CMD1 login packet. Keep this one pre-auth
		// request available to its captured fixture response; otherwise the client
		// reconnects forever without ever submitting the account ticket.
		if request.verified {
			if _, ok := client.responses[request.frame.ID]; ok {
				return dispatchNext
			}
		}
		return dispatchClose
	}
	if request.frame.Type != 1 || request.frame.ID != 1 {
		if client.loginAccountID == 0 {
			return dispatchClose
		}
		return dispatchNext
	}
	name, ticket, ok := loginAccountTicket(request.plaintext)
	host, _, peerErr := net.SplitHostPort(client.peer)
	if !request.verified || !ok || peerErr != nil || client.gameStore == nil {
		client.event(map[string]any{"kind": "login_refused", "reason": "invalid login request", "peer": client.peer})
		return dispatchClose
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	record, _, found, err := account.ConsumeTicket(ctx, client.gameStore, ticket, host)
	if err != nil || !found || record.Username != name || (client.loginAccountID != 0 && client.loginAccountID != record.ID) {
		client.event(map[string]any{"kind": "login_refused", "reason": "ticket rejected", "peer": client.peer})
		return dispatchClose
	}
	if client.loginAccountID != 0 {
		return dispatchNext
	}
	service, err := returnsys.NewService(client.gameStore.ReturnSystemRepository(record.ID), returnsys.DefaultConfig())
	if err != nil {
		client.event(map[string]any{"kind": "login_refused", "reason": "account services unavailable", "peer": client.peer})
		return dispatchClose
	}
	client.loginAccountID = record.ID
	client.loginReturnSystem = service
	if client.worldState != nil {
		client.worldState.account = record.ID
	}
	client.event(map[string]any{"kind": "account_login_bound", "account": record.Username, "account_id": record.ID, "peer": client.peer})
	return dispatchNext
}
