package main

import (
	"context"
	"encoding/binary"
	"path/filepath"
	"testing"

	"dfolan/internal/account"
	"dfolan/internal/database"
)

func TestLANLoginBindsOnlyTicketOwner(t *testing.T) {
	ctx := context.Background()
	store, err := database.Open(ctx, database.Config{
		Driver: database.DriverSQLite, SQLitePath: filepath.Join(t.TempDir(), "login.sqlite3"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	service, err := account.NewService(store, account.Config{Time: 1, Memory: 64, Threads: 1, KeyLen: 32})
	if err != nil {
		t.Fatal(err)
	}
	alice, err := service.Register(ctx, "alice", "alice-password")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := service.Register(ctx, "bob", "bob-password")
	if err != nil {
		t.Fatal(err)
	}
	runtime := &gatewayRuntime{config: Config{AccountAuth: true}, gameStore: store}
	connect := func(peer string) *gameConnection {
		return &gameConnection{gatewayRuntime: runtime, peer: peer, worldState: &worldSession{}, event: func(map[string]any) {}}
	}
	payload := func(name, ticket string) *clientRequest {
		request := &clientRequest{verified: true}
		request.frame.Type, request.frame.ID = 1, 1
		request.plaintext = binary.LittleEndian.AppendUint32(nil, uint32(len(name)))
		request.plaintext = append(request.plaintext, name...)
		request.plaintext = binary.LittleEndian.AppendUint32(request.plaintext, uint32(len(ticket)))
		request.plaintext = append(request.plaintext, ticket...)
		return request
	}
	a, b := connect("192.168.1.2:50001"), connect("192.168.1.3:50002")
	if got := a.authenticateLogin(&clientRequest{}); got != dispatchClose {
		t.Fatal("unauthenticated command was accepted")
	}
	at, err := service.Login(ctx, "alice", "alice-password")
	if err != nil {
		t.Fatal(err)
	}
	bt, err := service.Login(ctx, "bob", "bob-password")
	if err != nil {
		t.Fatal(err)
	}
	if got := a.authenticateLogin(payload("alice", at.Value)); got != dispatchNext {
		t.Fatalf("Alice login = %v", got)
	}
	if got := b.authenticateLogin(payload("alice", at.Value)); got != dispatchClose {
		t.Fatal("ticket was reused from another address")
	}
	if got := b.authenticateLogin(payload("bob", bt.Value)); got != dispatchNext {
		t.Fatalf("Bob login = %v", got)
	}
	if got := a.authenticateLogin(payload("bob", bt.Value)); got != dispatchClose {
		t.Fatal("authenticated connection changed accounts")
	}
	if a.accountID() != alice || b.accountID() != bob || a.worldState.account != alice || b.worldState.account != bob {
		t.Fatal("account identity leaked across connections")
	}
}
