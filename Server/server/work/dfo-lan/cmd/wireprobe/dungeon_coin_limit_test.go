package main

import (
	"context"
	"testing"
)

func TestSourceCoinLimitCountsCommittedRevivesAcrossDeaths(t *testing.T) {
	for _, limit := range []uint32{1, 3} {
		w, store, request := ceraReviveFixture(t, 0)
		w.activeDungeon.Definition.CoinLimit = limit
		store.balance = 150
		for n := uint32(1); n <= limit; n++ {
			w.pilotDeath.Dead = true
			w.pilotDeath.Sequence = n
			frame := []byte{41, byte(n)}
			if _, err := w.ceraRevive(context.Background(), store, request, frame); err != nil {
				t.Fatal(err)
			}
			if w.pilotDeath.CoinsUsed != n {
				t.Fatalf("used=%d want=%d", w.pilotDeath.CoinsUsed, n)
			}
			if _, err := w.ceraRevive(context.Background(), store, request, frame); err != nil {
				t.Fatal(err)
			}
			if w.pilotDeath.CoinsUsed != n {
				t.Fatal("replay consumed quota")
			}
		}
		balance := store.balance
		w.pilotDeath.Dead = true
		w.pilotDeath.Sequence++
		if _, err := w.ceraRevive(context.Background(), store, request, []byte{41, 99}); err == nil {
			t.Fatal("excess revive accepted")
		}
		if store.balance != balance || w.pilotDeath.CoinsUsed != limit {
			t.Fatal("rejected revive spent resources")
		}
		w.activeDungeon.RunID = "new-run"
		w.pilotDeath = &odysseyDeath{Run: "new-run", Dead: true, Sequence: 1}
		if _, err := w.ceraRevive(context.Background(), store, request, []byte{41, 100}); err != nil {
			t.Fatal(err)
		}
		if w.pilotDeath.CoinsUsed != 1 {
			t.Fatal("new run did not reset quota")
		}
	}
}

func TestSourceCoinLimitDoesNotCountFailedPayment(t *testing.T) {
	w, store, request := ceraReviveFixture(t, 0)
	w.activeDungeon.Definition.CoinLimit = 3
	store.balance = 0
	if _, err := w.ceraRevive(context.Background(), store, request, []byte{41, 2}); err == nil {
		t.Fatal("payment unexpectedly succeeded")
	}
	if w.pilotDeath.CoinsUsed != 0 {
		t.Fatal("failed payment consumed quota")
	}
}
