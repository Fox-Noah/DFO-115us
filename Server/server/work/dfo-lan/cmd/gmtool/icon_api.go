package main

import (
	"net/http"
	"strconv"
	"strings"

	"dfolan/internal/toolcmd/gmicons"
)

// iconReader opens the NPK set on the first icon request instead of during boot.
// Startup does not need item art, and the archive scan costs several seconds.
func (s *server) iconReader() *gmicons.Reader {
	s.iconMu.Lock()
	defer s.iconMu.Unlock()
	if s.iconInit {
		return s.icons
	}
	s.iconInit = true
	if s.iconSource == "" || s.iconPacks == "" {
		return nil
	}
	s.icons, s.iconErr = gmicons.Open(s.iconSource, s.iconPacks)
	if s.iconErr != nil {
		return nil
	}
	return s.icons
}

func (s *server) closeIcons() {
	s.iconMu.Lock()
	defer s.iconMu.Unlock()
	if s.icons != nil {
		s.icons.Close()
	}
}

// handleIcon serves real client item art for the GM workbench grids. The
// read-only icon reader is shared with the -desktop-icons stdio renderer.
func (s *server) handleIcon(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	reader := s.iconReader()
	if reader == nil {
		writeErr(w, http.StatusServiceUnavailable, "客户端图标目录未就绪。")
		return
	}
	raw := strings.TrimSpace(r.URL.Query().Get("ids"))
	if raw == "" {
		writeErr(w, http.StatusBadRequest, "缺少 ids 参数。")
		return
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 120 {
		writeErr(w, http.StatusBadRequest, "一次最多查询 120 个物品图标。")
		return
	}
	icons := make(map[string]gmicons.Icon, len(parts))
	for _, part := range parts {
		id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
		if err != nil || id == 0 {
			continue
		}
		icons[strconv.FormatUint(id, 10)] = reader.Icon(uint32(id))
	}
	writeJSON(w, map[string]any{"icons": icons})
}
