package main

// 网页版 GM 的试衣间预览 HTTP 入口。
// 只读客户端 PVF / ImagePacks2，不写存档；用 GET 走 auth 的只读放行分支。

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (s *server) handleAppearancePreview(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	s.appearanceMu.Lock()
	defer s.appearanceMu.Unlock()

	account, _ := strconv.ParseInt(r.URL.Query().Get("account"), 10, 64)
	character, _ := strconv.ParseInt(r.URL.Query().Get("character"), 10, 64)
	job := r.URL.Query().Get("job")
	action := r.URL.Query().Get("action")
	if action == "" {
		action = "rest"
	}
	ids := []uint32{}
	for _, part := range strings.Split(r.URL.Query().Get("items"), ",") {
		id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
		if err == nil && id > 0 {
			ids = append(ids, uint32(id))
		}
	}
	body, _ := json.Marshal(map[string]any{
		"account": account, "character": character, "job": job,
		"items": ids, "action": action,
	})
	result, err := s.bridgeAppearancePreview(body)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	writeJSON(w, result)
}

// 供前端 gm.call 风格调用：POST /api/gm/call
// body: {"method":"appearance.preview","body":{...}}
// 只在 auth 之前读 body，因此不需要绕过写门控；这里用 GET 不可行，改为独立注册不过 auth 写门控的路由。
func (s *server) handleGMAppearanceCall(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodPost, nil) {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeErr(w, 400, "请求读取失败：%v", err)
		return
	}
	var env struct {
		Method string          `json:"method"`
		Query  map[string]any  `json:"query"`
		Body   json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		writeErr(w, 400, "请求格式错误：%v", err)
		return
	}
	s.appearanceMu.Lock()
	defer s.appearanceMu.Unlock()
	q := url.Values{}
	for key, value := range env.Query {
		q.Set(key, gmCallString(value))
	}
	profile := avatarJob(q.Get("preview_job"))
	var result any
	switch env.Method {
	case "appearance.preview":
		result, err = s.bridgeAppearancePreview(env.Body)
	case "appearance.share":
		result, err = s.bridgeAvatarShare(env.Body)
	case "appearance.share.apply":
		result, err = s.bridgeAvatarShareApply(env.Body)
	case "items", "avatar.catalog":
		result, err = s.bridgeAvatarCatalog(q, profile)
	case "avatar.sets":
		result, err = s.bridgeAvatarSets(q, profile)
	default:
		writeErr(w, 400, "不支持的 GM 调用：%s", env.Method)
		return
	}
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	writeJSON(w, result)
}

func gmCallString(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case string:
		return value
	case float64:
		return strconv.FormatInt(int64(value), 10)
	case bool:
		return strconv.FormatBool(value)
	default:
		b, _ := json.Marshal(value)
		return string(b)
	}
}

// 下面的 GET 端点是 Flutter 工作台用的只读快捷入口，语义与 gm.call 一致。
func (s *server) handleAvatarCatalog(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	s.appearanceMu.Lock()
	defer s.appearanceMu.Unlock()
	result, err := s.bridgeAvatarCatalog(r.URL.Query(), avatarJob(r.URL.Query().Get("preview_job")))
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	writeJSON(w, result)
}

func (s *server) handleAvatarSets(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	s.appearanceMu.Lock()
	defer s.appearanceMu.Unlock()
	result, err := s.bridgeAvatarSets(r.URL.Query(), avatarJob(r.URL.Query().Get("preview_job")))
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	writeJSON(w, result)
}

func (s *server) handleAvatarShare(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	s.appearanceMu.Lock()
	defer s.appearanceMu.Unlock()
	ids := []uint32{}
	for _, part := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32); err == nil && id > 0 {
			ids = append(ids, uint32(id))
		}
	}
	body, _ := json.Marshal(map[string]any{"ids": ids})
	result, err := s.bridgeAvatarShare(body)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	writeJSON(w, result)
}

func (s *server) handleAvatarShareApply(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	s.appearanceMu.Lock()
	defer s.appearanceMu.Unlock()
	body, _ := json.Marshal(map[string]any{"code": r.URL.Query().Get("code")})
	result, err := s.bridgeAvatarShareApply(body)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	writeJSON(w, result)
}
