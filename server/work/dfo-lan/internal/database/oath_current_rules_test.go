package database

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

func TestCurrentOathSelectionUsesBoundRulesAndPreservesSavedChoice(t *testing.T) {
	s, account, role, version := sqliteAbsenceStore(t)
	ctx := context.Background()
	_, _, err := s.CommitCharacterEvent(ctx, account, role.ID, version, "current-oath-fixture", "fixture", func(Character) (json.RawMessage, json.RawMessage, error) {
		return json.RawMessage(`{"level":100,"inventory":{"worn":[{"slot":47,"template":77}]}}`), json.RawMessage(`{}`), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	minimum := 100
	s.SetOathEquipmentEligibility(func(id uint32, level int) error {
		if id != 77 || level < minimum {
			return fmt.Errorf("current core ineligible")
		}
		return nil
	})
	selected, err := s.EquippedOathSelection(ctx, account, role.ID)
	if err != nil || selected.Option != 1 {
		t.Fatal(selected, err)
	}
	selected, err = s.SelectEquippedOathOption(ctx, account, role.ID, 77, 2)
	if err != nil || selected.Option != 2 {
		t.Fatal(selected, err)
	}
	if _, err = s.SelectEquippedOathOption(ctx, account, role.ID, 88, 3); err == nil {
		t.Fatal("foreign unworn core accepted")
	}
	minimum = 110
	selected, err = s.EquippedOathSelection(ctx, account, role.ID)
	if err != nil || selected.Option != 0 {
		t.Fatal(selected, err)
	}
	if _, err = s.SelectEquippedOathOption(ctx, account, role.ID, 77, 3); err == nil {
		t.Fatal("current minimum ignored")
	}
	minimum = 100
	selected, err = s.EquippedOathSelection(ctx, account, role.ID)
	if err != nil || selected.Option != 2 {
		t.Fatal("saved choice lost after temporary ineligibility", selected, err)
	}
	s.SetOathEquipmentEligibility(nil)
	if _, err = s.EquippedOathSelection(ctx, account, role.ID); err == nil {
		t.Fatal("missing provider accepted")
	}
}
