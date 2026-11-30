package main

import (
	"context"
	"log"
	"net/http"
	"time"
)

type clearAccountsRequest struct {
	Confirm bool `json:"confirm"`
}

// handleClearAccounts 删除存档里的全部账号与角色数据。该操作是全局写操作，
// 不能走在线 GM 的单角色桥；由 GM 后端直接操作 SQLite，并在清空前自动备份。
func (s *server) handleClearAccounts(w http.ResponseWriter, r *http.Request) {
	var req clearAccountsRequest
	if !dashboardRequest(w, r, http.MethodPost, &req) {
		return
	}
	if !req.Confirm {
		writeErr(w, 400, "缺少清空确认")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	if s.edition != nil {
		s.edition.writeMu.Lock()
		defer s.edition.writeMu.Unlock()
		backup, err := s.edition.backup(ctx)
		if err != nil {
			writeErr(w, 500, "清空前自动备份失败，未修改：%v", err)
			return
		}
		log.Printf("GM 清空账号数据前已备份：%s", backup.Name)
	}
	cleared, err := s.admin.Store.ClearAccounts(ctx)
	if err != nil {
		writeErr(w, 500, "清空账号数据失败：%v", err)
		return
	}
	log.Printf("GM 已清空 %d 个账号及其角色数据", cleared)
	writeJSON(w, map[string]any{"ok": true, "cleared": cleared, "accounts_remaining": 0})
}
