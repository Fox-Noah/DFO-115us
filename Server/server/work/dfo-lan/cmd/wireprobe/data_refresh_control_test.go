package main

import (
	"dfolan/internal/inventory"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestEquipmentRefreshControlRequest(t *testing.T) {
	metadataPath := filepath.Join(t.TempDir(), "equipment-refresh.json")
	calls := 0
	control, err := startEquipmentRefreshControl(metadataPath, func() (inventory.EquipmentRefreshResult, error) {
		calls++
		if calls == 2 {
			return inventory.EquipmentRefreshResult{}, errors.New("current PVF parse failed")
		}
		return inventory.EquipmentRefreshResult{Registered: 9, Changed: 1, Reused: 8}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	raw, err := os.ReadFile(metadataPath)
	if err != nil {
		t.Fatal(err)
	}
	var metadata struct {
		Endpoint string `json:"endpoint"`
		PID      int    `json:"pid"`
	}
	if err := json.Unmarshal(raw, &metadata); err != nil || metadata.PID != os.Getpid() {
		t.Fatalf("metadata=%s err=%v", raw, err)
	}
	for attempt, finalKind := range []string{"complete", "error"} {
		response, err := http.Post(metadata.Endpoint, "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		decoder := json.NewDecoder(response.Body)
		var progress, final struct {
			Kind   string                           `json:"kind"`
			Error  string                           `json:"error"`
			Result inventory.EquipmentRefreshResult `json:"result"`
		}
		if err := decoder.Decode(&progress); err != nil {
			t.Fatal(err)
		}
		if err := decoder.Decode(&final); err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if progress.Kind != "progress" || final.Kind != finalKind || calls != attempt+1 {
			t.Fatalf("progress=%+v final=%+v calls=%d", progress, final, calls)
		}
		if attempt == 0 && final.Result.Changed != 1 {
			t.Fatalf("result %+v", final.Result)
		}
		if attempt == 1 && final.Error != "current PVF parse failed" {
			t.Fatalf("failure %+v", final)
		}
	}
	if err := control.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(metadataPath); !os.IsNotExist(err) {
		t.Fatalf("discovery file left after close: %v", err)
	}
}
