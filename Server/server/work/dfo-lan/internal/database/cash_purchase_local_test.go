package database

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCashPurchaseLocalSourceRefreshPreservesLegacyReplay(t *testing.T) {
	s, ctx := sqlcTestStore(t)
	account, err := s.DevelopmentAccount(ctx, "cash-source-fixture")
	if err != nil {
		t.Fatal(err)
	}
	role, err := s.CreateCharacter(ctx, Character{AccountID: account, Name: "CashSourceFixture", ConfigVersion: strings.Repeat("b", 64), State: json.RawMessage(`{"level":15}`), Request: []byte{0, 255}}, 24)
	if err != nil {
		t.Fatal(err)
	}
	o := cashFixture()
	o.Account, o.Character, o.Source = account, role.ID, "local-current-source"
	q := s.engine.(*sqliteEngine).q
	if _, err = q.exec(ctx, `INSERT INTO account_currency(account_id,cera) VALUES(?,10000) ON CONFLICT(account_id) DO UPDATE SET cera=10000`, account); err != nil {
		t.Fatal(err)
	}
	r, applied, err := s.PurchaseCash(ctx, o)
	if err != nil || !applied || r.After != 6820 {
		t.Fatalf("purchase: %+v %v %v", r, applied, err)
	}
	legacyRaw, _ := json.Marshal(o)
	legacyDigest := fmt.Sprintf("%x", sha256.Sum256(legacyRaw))
	if _, err = q.exec(ctx, `UPDATE cash_orders SET digest=? WHERE account_id=? AND order_key=?`, legacyDigest, account, o.Key); err != nil {
		t.Fatal(err)
	}
	o.Source = "after-local-pvf-refresh"
	replay, applied, err := s.PurchaseCash(ctx, o)
	if err != nil || applied || replay.Deliveries[0].ID != r.Deliveries[0].ID {
		t.Fatalf("replay: %+v %v %v", replay, applied, err)
	}
	var balance int64
	var digest string
	if err = q.queryRow(ctx, `SELECT cera FROM account_currency WHERE account_id=?`, account).Scan(&balance); err != nil {
		t.Fatal(err)
	}
	if err = q.queryRow(ctx, `SELECT digest FROM cash_orders WHERE account_id=? AND order_key=?`, account, o.Key).Scan(&digest); err != nil {
		t.Fatal(err)
	}
	if balance != 6820 || digest != legacyDigest {
		t.Fatalf("replay mutated balance/digest: %d %s", balance, digest)
	}
	o.Lines = append([]CashOrderLine(nil), o.Lines...)
	o.Lines[0].AvatarOption = 1
	if _, _, err = s.PurchaseCash(ctx, o); err == nil {
		t.Fatal("changed business request replay accepted")
	}
}
