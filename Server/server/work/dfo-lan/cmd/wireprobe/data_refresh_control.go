package main

import (
	"dfolan/internal/inventory"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// The control endpoint only refreshes the catalog; it has no process or role
// lifecycle operations. Discovery is written beside this package's runtime.
type equipmentRefreshControl struct {
	server       *http.Server
	metadataPath string
	endpoint     string
}

func startEquipmentRefreshControl(metadataPath string, refresh func() (inventory.EquipmentRefreshResult, error)) (io.Closer, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	endpoint := "http://" + listener.Addr().String() + "/data/refresh"
	executable, err := os.Executable()
	if err != nil {
		listener.Close()
		return nil, err
	}
	metadata, err := json.Marshal(map[string]any{"endpoint": endpoint, "pid": os.Getpid(), "executable": executable, "domains": []string{"equipment"}})
	if err != nil {
		listener.Close()
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(metadataPath), 0755); err != nil {
		listener.Close()
		return nil, err
	}
	if err = os.WriteFile(metadataPath, metadata, 0644); err != nil {
		listener.Close()
		return nil, err
	}
	var refreshMu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/data/refresh", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		if !refreshMu.TryLock() {
			http.Error(w, "服务器数据正在更新，请等待当前更新完成", http.StatusConflict)
			return
		}
		defer refreshMu.Unlock()
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		enc := json.NewEncoder(w)
		enc.Encode(map[string]any{"kind": "progress", "stage": "正在读取本包PVF并更新装备数据", "domain": "equipment"})
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		result, err := refresh()
		if err != nil {
			enc.Encode(map[string]any{"kind": "error", "error": err.Error(), "domain": "equipment"})
			return
		}
		enc.Encode(map[string]any{"kind": "complete", "result": result, "domain": "equipment"})
	})
	control := &equipmentRefreshControl{server: &http.Server{Handler: mux}, metadataPath: metadataPath, endpoint: endpoint}
	go control.server.Serve(listener)
	return control, nil
}

func (c *equipmentRefreshControl) Close() error {
	err := c.server.Close()
	// A later server instance may already have published its own discovery file.
	var metadata struct {
		Endpoint string `json:"endpoint"`
	}
	if raw, readErr := os.ReadFile(c.metadataPath); readErr == nil && json.Unmarshal(raw, &metadata) == nil && metadata.Endpoint == c.endpoint {
		if removeErr := os.Remove(c.metadataPath); err == nil {
			err = removeErr
		}
	}
	return err
}
