package main

import (
	"context"
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/character"
	"dfolan/internal/database"
	"dfolan/internal/inventory"
	"dfolan/internal/localgm"
	"dfolan/internal/quest"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type gmCommand struct {
	Account     int64                      `json:"account"`
	Character   int64                      `json:"character"`
	GrantID     string                     `json:"grant_id"`
	Reason      string                     `json:"reason"`
	Action      string                     `json:"action"`
	Revision    string                     `json:"revision,omitempty"`
	Value       uint32                     `json:"value,omitempty"`
	Secondary   uint32                     `json:"secondary,omitempty"`
	Template    uint32                     `json:"template,omitempty"`
	Amount      uint32                     `json:"amount,omitempty"`
	Container   string                     `json:"container,omitempty"`
	Slot        uint16                     `json:"slot,omitempty"`
	Equipment   *inventory.GMEquipment     `json:"equipment,omitempty"`
	IDs         []uint16                   `json:"ids,omitempty"`
	MailIDs     []int64                    `json:"mail_ids,omitempty"`
	Message     string                     `json:"message,omitempty"`
	Mail        bool                       `json:"mail,omitempty"`
	VP          *character.GMVariationEdit `json:"vp,omitempty"`
	Profession  byte                       `json:"profession,omitempty"`
	Advancement byte                       `json:"advancement,omitempty"`
	Awakening   byte                       `json:"awakening,omitempty"`
	SlotMask    byte                       `json:"slot_mask,omitempty"`
}

func stateRevision(raw json.RawMessage) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func patchField(raw json.RawMessage, key string, value any) (json.RawMessage, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, fmt.Errorf("存档不是对象")
	}
	v, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	doc[key] = v
	return json.Marshal(doc)
}
func patchInventory(raw json.RawMessage, key string, value any) (json.RawMessage, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	inv, err := patchField(doc["inventory"], key, value)
	if err != nil {
		return nil, err
	}
	doc["inventory"] = inv
	return json.Marshal(doc)
}
func (s *server) gmRole(r *http.Request) (database.Character, error) {
	a, _ := strconv.ParseInt(r.URL.Query().Get("account"), 10, 64)
	id, _ := strconv.ParseInt(r.URL.Query().Get("character"), 10, 64)
	c, err := s.admin.Store.AdminCharacter(r.Context(), id)
	if err == nil && (a <= 0 || c.AccountID != a) {
		err = fmt.Errorf("账号与角色不匹配")
	}
	return c, err
}
func (s *server) registerGMOperations(mux *http.ServeMux) {
	mux.HandleFunc("/api/gm/snapshot", s.auth(s.handleGMSnapshot))
	mux.HandleFunc("/api/gm/quests", s.auth(s.handleGMQuests))
	mux.HandleFunc("/api/gm/mailbox", s.auth(s.handleGMMailbox))
	mux.HandleFunc("/api/gm/materials", s.auth(s.handleGMMaterials))
	mux.HandleFunc("/api/gm/vp", s.auth(s.handleGMVP))
	mux.HandleFunc("/api/gm/advancement", s.auth(s.handleGMAdvancement))
	mux.HandleFunc("/api/gm/command", s.auth(s.handleGMCommand))
}

type gmInventoryRow struct {
	Container  string                 `json:"container"`
	Slot       uint16                 `json:"slot"`
	Template   uint32                 `json:"template"`
	Name       string                 `json:"name"`
	Amount     uint32                 `json:"amount"`
	Equipment  *inventory.GMEquipment `json:"equipment,omitempty"`
	Durability uint16                 `json:"durability,omitempty"`
}

func (s *server) itemName(id uint32) string {
	if it, ok := s.index.Get(id); ok {
		return it.Name
	}
	return fmt.Sprint("ID ", id)
}
func (s *server) handleGMSnapshot(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	c, err := s.gmRole(r)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	b, err := inventory.ReadBag(c.State)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	rows := []gmInventoryRow{}
	stack := func(container string, items []inventory.BagItem) {
		for _, it := range items {
			rows = append(rows, gmInventoryRow{Container: container, Slot: it.Slot, Template: it.Template, Name: s.itemName(it.Template), Amount: it.Amount})
		}
	}
	gear := func(container string, items []inventory.BagEquipment) {
		for _, it := range items {
			v := inventory.GMEquipmentValues(it)
			rows = append(rows, gmInventoryRow{Container: container, Slot: it.Slot, Template: it.Template, Name: s.itemName(it.Template), Amount: 1, Equipment: &v, Durability: it.Durability})
		}
	}
	stack("items", b.Items)
	stack("pet_items", b.PetItems)
	gear("equipment", b.Equipment)
	gear("worn", b.Worn)
	spaces := []int{}
	for space := range b.Special {
		spaces = append(spaces, int(space))
	}
	sort.Ints(spaces)
	for _, space := range spaces {
		gear(fmt.Sprintf("special:%d", space), b.Special[byte(space)])
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(c.State, &fields)
	cera, err := s.admin.Store.AccountCera(r.Context(), c.AccountID)
	if err != nil {
		writeErr(w, 500, "%v", err)
		return
	}
	writeJSON(w, map[string]any{"revision": stateRevision(c.State), "items": rows, "gold": b.Gold, "coin": b.Coin, "cera": cera, "skill_points": fields["skill_points"], "expand_equip_flags": b.ExpandEquipFlags, "source": c.ConfigVersion})
}
func (s *server) handleGMVP(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	c, err := s.gmRole(r)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	if s.edition.skills == nil {
		writeErr(w, 503, "115技能源尚未准备")
		return
	}
	v, err := s.edition.skills.GMVariationView(character.Character{ID: c.ID, AccountID: c.AccountID, Profession: c.Profession, ConfigVersion: c.ConfigVersion, State: c.State})
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	writeJSON(w, v)
}

// handleGMAdvancement 暴露当前职业在 PVF 里可用的转职分支与觉醒阶段。
// GM 页面不猜编码：分支来自 [growtype N]，阶段来自对应分支的 [awakening N] 授技表。
func (s *server) handleGMAdvancement(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	if s.edition == nil || s.edition.skills == nil {
		writeErr(w, 503, "115 职业源尚未准备")
		return
	}
	role, err := s.gmRole(r)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	prof, ok := s.edition.skills.Catalog.Professions[role.Profession]
	if !ok {
		writeErr(w, 404, "当前职业不在 PVF 职业表中")
		return
	}
	var state character.State
	if err := json.Unmarshal(role.State, &state); err != nil {
		writeErr(w, 400, "角色存档无法解析：%v", err)
		return
	}
	type option struct {
		ID    byte   `json:"id"`
		Label string `json:"label"`
	}
	branches := make([]option, 0, len(prof.AdvancementGrowth))
	for id := range prof.AdvancementGrowth {
		if id == 0 {
			continue
		}
		label := prof.GrowthNames[id]
		if label == "" {
			label = fmt.Sprintf("转职 %d", id)
		}
		branches = append(branches, option{ID: id, Label: label})
	}
	sort.Slice(branches, func(i, j int) bool { return branches[i].ID < branches[j].ID })
	awakenings := make([]option, 0)
	if state.Advancement <= 15 {
		for id := range prof.AwakeningSkills[state.Advancement] {
			if id == 0 {
				continue
			}
			label := prof.AwakeningNames[state.Advancement][id-1]
			if label == "" {
				label = fmt.Sprintf("觉醒 %d", id)
			}
			awakenings = append(awakenings, option{ID: id, Label: label})
		}
	}
	sort.Slice(awakenings, func(i, j int) bool { return awakenings[i].ID < awakenings[j].ID })
	jobs := make([]option, 0, len(s.edition.skills.Catalog.Professions))
	for id, p := range s.edition.skills.Catalog.Professions {
		label := p.GrowthNames[0]
		if label == "" {
			label = fmt.Sprintf("职业 %d", id)
		}
		jobs = append(jobs, option{ID: id, Label: label})
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].ID < jobs[j].ID })
	currentProfession := prof.GrowthNames[0]
	if currentProfession == "" {
		currentProfession = fmt.Sprintf("职业 %d", role.Profession)
	}
	currentAdvancement := "未转职"
	if state.Advancement > 0 {
		currentAdvancement = prof.GrowthNames[state.Advancement]
		if currentAdvancement == "" {
			currentAdvancement = fmt.Sprintf("转职 %d", state.Advancement)
		}
	}
	currentAwakening := "未觉醒"
	if state.Awakening > 0 {
		currentAwakening = prof.AwakeningNames[state.Advancement][state.Awakening-1]
		if currentAwakening == "" {
			currentAwakening = fmt.Sprintf("觉醒 %d", state.Awakening)
		}
	}
	writeJSON(w, map[string]any{
		"profession":  role.Profession,
		"advancement": state.Advancement,
		"awakening":   state.Awakening,
		"current":     map[string]any{"profession": currentProfession, "advancement": currentAdvancement, "awakening": currentAwakening},
		"jobs":        jobs,
		"branches":    branches,
		"awakenings":  awakenings,
	})
}

func (s *server) handleGMQuests(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	c, err := s.gmRole(r)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	saved, err := s.admin.Store.Quests(r.Context(), c.AccountID, c.ID)
	if err != nil {
		writeErr(w, 500, "%v", err)
		return
	}
	states := map[uint32]database.QuestState{}
	for _, v := range saved {
		states[uint32(v.ID)] = v
	}
	ids := []int{}
	for id := range s.edition.quests.Quests {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	rows := []map[string]any{}
	q := strings.ToLower(r.URL.Query().Get("q"))
	filter := r.URL.Query().Get("status")
	for _, id := range ids {
		d := s.edition.quests.Quests[uint32(id)]
		name := questName(d)
		state := states[uint32(id)]
		status := "available"
		if state.Status != "" {
			status = state.Status
		}
		if status == "accepted" && state.Progress == 0 {
			status = "ready"
		}
		if filter != "" && filter != status {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(name), q) && !strings.Contains(strconv.Itoa(id), q) {
			continue
		}
		rows = append(rows, map[string]any{"id": id, "name": name, "status": status, "progress": state.Progress, "model": state.ProgressModel, "level": d.MinimumLevel, "maximum_level": d.MaximumLevel, "kind": d.Kind, "prerequisites": d.Prerequisites, "pending": d.Pending})
		if len(rows) >= 500 {
			break
		}
	}
	writeJSON(w, map[string]any{"quests": rows, "catalog_count": len(ids), "returned": len(rows)})
}
func questName(d catalog.QuestDefinition) string {
	for i, t := range d.Script.Cells {
		if t.Text == "[name]" && i+1 < len(d.Script.Cells) {
			return d.Script.Cells[i+1].Text
		}
	}
	return fmt.Sprintf("任务 %d", d.ID)
}
func (s *server) handleGMMailbox(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	c, err := s.gmRole(r)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	mail, err := s.admin.Store.Mailbox(r.Context(), c.AccountID, c.ID)
	if err != nil {
		writeErr(w, 500, "%v", err)
		return
	}
	rows := []map[string]any{}
	for _, m := range mail {
		names := []string{}
		for _, a := range m.Assets {
			if a.Gold != 0 {
				names = append(names, fmt.Sprintf("金币 %d", a.Gold))
			}
			if len(a.Item) > 0 {
				var item inventory.MailItem
				if json.Unmarshal(a.Item, &item) == nil {
					if item.Stack != nil {
						names = append(names, fmt.Sprintf("%s ×%d", s.itemName(item.Stack.Template), item.Stack.Amount))
					}
					if item.Equipment != nil {
						names = append(names, s.itemName(item.Equipment.Template))
					}
				}
			}
		}
		rows = append(rows, map[string]any{"id": m.ID, "sender": m.SenderName, "text": m.Text, "status": m.Status, "attachments": strings.Join(names, "；"), "assets": m.Assets, "expires_at": m.ExpiresAt})
	}
	writeJSON(w, map[string]any{"mail": rows})
}
func (s *server) handleGMMaterials(w http.ResponseWriter, r *http.Request) {
	if !dashboardRequest(w, r, http.MethodGet, nil) {
		return
	}
	c, err := s.gmRole(r)
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	raw, err := s.admin.Store.AccountMaterials(r.Context(), c.AccountID)
	if err != nil {
		writeErr(w, 500, "%v", err)
		return
	}
	m, err := inventory.ReadAccountMaterials(raw)
	if err != nil {
		writeErr(w, 500, "%v", err)
		return
	}
	rows := []map[string]any{}
	for _, it := range s.index.items {
		if space, slot, ok := inventory.AccountMaterialTarget(it.ID); ok {
			rows = append(rows, map[string]any{"template": it.ID, "name": it.Name, "space": space, "slot": slot, "amount": m.Count(it.ID)})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i]["template"].(uint32) < rows[j]["template"].(uint32) })
	writeJSON(w, map[string]any{"materials": rows})
}

// applyJobState 切换职业时只重置进阶字段；已学技能不在这里猜测重建，
// 由调用方按 PVF 校验职业存在，并把职业列与存档放在同一个审计事务里写。
func applyJobState(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	var state character.State
	_ = json.Unmarshal(raw, &state)
	if state.AdvancementRevision == ^uint64(0) {
		return nil, fmt.Errorf("advancement revision exhausted")
	}
	fields["advancement"], _ = json.Marshal(byte(0))
	fields["awakening"], _ = json.Marshal(byte(0))
	fields["advancement_revision"], _ = json.Marshal(state.AdvancementRevision + 1)
	return json.Marshal(fields)
}

// applyPointsState 只改余额，不动已学技能：SP 写 skill_points[0]，
// TP / VP 按版本共用 technique_points[0]（90 系是 TP，115 是 VP），另一套余额保留。
func applyPointsState(raw json.RawMessage, sp, tpOrVp uint32) (json.RawMessage, error) {
	if sp > 65535 || tpOrVp > 65535 {
		return nil, fmt.Errorf("技能点超出客户端范围")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	var skill [2]uint16
	if old, ok := fields["skill_points"]; ok {
		_ = json.Unmarshal(old, &skill)
	}
	skill[0] = uint16(sp)
	fields["skill_points"], _ = json.Marshal(skill)
	var technique [2]uint16
	if old, ok := fields["technique_points"]; ok {
		_ = json.Unmarshal(old, &technique)
	}
	technique[0] = uint16(tpOrVp)
	fields["technique_points"], _ = json.Marshal(technique)
	return json.Marshal(fields)
}

func mergeStateFields(fields map[string]json.RawMessage, patch json.RawMessage) error {
	var next map[string]json.RawMessage
	if err := json.Unmarshal(patch, &next); err != nil {
		return err
	}
	for key, value := range next {
		fields[key] = value
	}
	return nil
}

// applyAdvanceState 依次调用域服务计算转职 / 觉醒后的存档，再把补丁合并进原存档。
// 0 表示保持原值；服务自身会校验分支、觉醒顺序和 PVF 授技表。
func (s *server) applyAdvanceState(role database.Character, advancement, awakening byte) (json.RawMessage, error) {
	if s.edition == nil || s.edition.skills == nil {
		return nil, fmt.Errorf("115 职业源尚未准备")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(role.State, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		fields = map[string]json.RawMessage{}
	}
	if advancement > 0 {
		patch, err := s.edition.skills.ApplyAdvancement(role, advancement)
		if err != nil {
			return nil, err
		}
		if err := mergeStateFields(fields, patch); err != nil {
			return nil, err
		}
		role.State, _ = json.Marshal(fields)
	}
	if awakening > 0 {
		patch, err := s.edition.skills.ApplyAwakening(role, awakening)
		if err != nil {
			return nil, err
		}
		if err := mergeStateFields(fields, patch); err != nil {
			return nil, err
		}
	}
	return json.Marshal(fields)
}

func (s *server) handleGMCommand(w http.ResponseWriter, r *http.Request) {
	var req gmCommand
	if !dashboardRequest(w, r, http.MethodPost, &req) {
		return
	}
	if req.Account <= 0 || req.Character <= 0 || len(req.GrantID) < 8 || len(req.GrantID) > 128 || strings.TrimSpace(req.Reason) == "" || len(req.Reason) > 500 {
		writeErr(w, 400, "请选择账号和角色，并填写操作原因")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	details, _ := json.Marshal(req)
	g := database.Grant{ID: req.GrantID, AccountID: req.Account, Character: req.Character, Reason: req.Reason, Operator: "gm-" + s.edition.kind, Details: details}
	if req.Action == "cera_set" {
		balance, err := s.admin.Store.AccountCera(ctx, req.Account)
		if err != nil || balance > uint64(^uint32(0)) {
			writeErr(w, 400, "点券余额无法编码，请检查账号")
			return
		}
		g.Cera = int64(req.Value) - int64(balance)
		g.MaxCera = uint64(^uint32(0))
	}
	result, err := s.admin.Store.ApplyGrantTx(ctx, g, func(tx *database.Tx, c database.Character) (json.RawMessage, json.RawMessage, error) {
		if req.Revision != "" && req.Revision != stateRevision(c.State) {
			return nil, nil, fmt.Errorf("角色存档已改变，请刷新后重试")
		}
		state := c.State
		var err error
		receipt := map[string]any{"action": req.Action, "request": req}
		switch req.Action {
		case "gold_set", "coin_set":
			key := "gold"
			if req.Action == "coin_set" {
				key = "coin"
			}
			state, err = patchInventory(state, key, req.Value)
		case "cera_set":
		case "sp_set":
			if req.Value > 65535 || req.Secondary > 65535 {
				return nil, nil, fmt.Errorf("技能点超出客户端范围")
			}
			state, err = patchField(state, "skill_points", [2]uint16{uint16(req.Value), uint16(req.Secondary)})
		case "vp_points_set":
			if req.Value > 65535 || req.Secondary > 65535 {
				return nil, nil, fmt.Errorf("VP点数超出客户端范围")
			}
			state, err = patchField(state, "technique_points", [2]uint16{uint16(req.Value), uint16(req.Secondary)})
		case "vp_set":
			if req.VP == nil || s.edition.skills == nil {
				return nil, nil, fmt.Errorf("缺少115 VP配置或技能源")
			}
			state, err = s.edition.skills.GMEditVariations(character.Character{ID: c.ID, AccountID: c.AccountID, Profession: c.Profession, ConfigVersion: c.ConfigVersion, State: c.State}, *req.VP)
		case "item_delete", "item_edit":
			state, err = s.editGMItem(state, req)
		case "item_grant":
			var assets []database.MailAsset
			state, assets, err = s.grantGMItem(state, req)
			if err == nil && req.Mail {
				var mid int64
				mid, err = tx.GMSystemMail(ctx, req.Message, assets)
				receipt["mail_id"] = mid
			}
		case "mail_send":
			assets := []database.MailAsset{}
			if req.Value > 0 {
				assets = append(assets, database.MailAsset{Gold: req.Value})
			}
			if req.Template > 0 {
				copyReq := req
				copyReq.Mail = true
				var itemAssets []database.MailAsset
				_, itemAssets, err = s.grantGMItem(state, copyReq)
				assets = append(assets, itemAssets...)
			}
			if err == nil {
				var mid int64
				mid, err = tx.GMSystemMail(ctx, req.Message, assets)
				receipt["mail_id"] = mid
			}
		case "mail_delete":
			err = tx.GMDeleteMail(ctx, req.MailIDs)
		case "material_set":
			if _, _, ok := inventory.AccountMaterialTarget(req.Template); !ok {
				return nil, nil, fmt.Errorf("物品不属于115晶体仓库")
			}
			if _, ok := s.index.Get(req.Template); !ok {
				return nil, nil, fmt.Errorf("当前PVF没有该物品")
			}
			err = tx.GMMaterials(ctx, func(raw json.RawMessage) (json.RawMessage, error) {
				m, e := inventory.ReadAccountMaterials(raw)
				if e != nil {
					return nil, e
				}
				slot, _ := inventory.AccountMaterialSlot(req.Template)
				if m.Counts == nil {
					m.Counts = map[uint16]uint32{}
				}
				m.Counts[slot] = req.Value
				return patchField(rawOrObject(raw), "counts", m.Counts)
			})
		case "job_set":
			if req.Profession == 0 || s.edition == nil || s.edition.skills == nil {
				return nil, nil, fmt.Errorf("请选择有效职业")
			}
			if _, ok := s.edition.skills.Catalog.Professions[req.Profession]; !ok {
				return nil, nil, fmt.Errorf("当前 PVF 没有该职业")
			}
			state, err = applyJobState(state)
			if err == nil {
				err = tx.SetCharacterProfession(context.Background(), req.Profession)
			}
		case "points_set":
			state, err = applyPointsState(state, req.Value, req.Secondary)
		case "advance_set":
			if req.Profession > 0 && req.Profession != c.Profession {
				if s.edition == nil || s.edition.skills == nil {
					return nil, nil, fmt.Errorf("115 职业源尚未准备")
				}
				if _, ok := s.edition.skills.Catalog.Professions[req.Profession]; !ok {
					return nil, nil, fmt.Errorf("当前 PVF 没有该职业")
				}
				state, err = applyJobState(state)
				if err == nil {
					err = tx.SetCharacterProfession(context.Background(), req.Profession)
				}
				if err == nil {
					c.Profession = req.Profession
					req.Advancement, req.Awakening = 0, 0
				}
			}
			if err == nil {
				state, err = s.applyAdvanceState(c, req.Advancement, req.Awakening)
			}
		case "slot_unlock":
			if req.SlotMask == 0 {
				return nil, nil, fmt.Errorf("缺少要开启的装备栏")
			}
			state, err = inventory.UnlockEquipSlots(state, req.SlotMask)
		case "quest_ready", "quest_complete", "quest_abandon":
			if c.ConfigVersion != s.edition.quests.Source.SaveIdentity() {
				return nil, nil, fmt.Errorf("任务与角色来源不一致")
			}
			seen := map[uint16]bool{}
			for _, id := range req.IDs {
				if id == 0 || id == 65535 || seen[id] {
					return nil, nil, fmt.Errorf("任务编号无效或重复")
				}
				seen[id] = true
				d, ok := s.edition.quests.Quests[uint32(id)]
				if !ok {
					return nil, nil, fmt.Errorf("当前PVF没有任务%d", id)
				}
				if req.Action == "quest_ready" {
					if _, _, e := quest.InitialProgress(d); e != nil {
						return nil, nil, fmt.Errorf("任务%d目标模型未确认，不能标为可交：%v", id, e)
					}
				}
			}
			err = tx.GMQuests(ctx, req.IDs, req.Action, c.ConfigVersion)
		default:
			return nil, nil, fmt.Errorf("未知GM操作")
		}
		if err != nil {
			return nil, nil, err
		}
		rec, err := json.Marshal(receipt)
		return state, rec, err
	})
	if err != nil {
		writeErr(w, 400, "%v", err)
		return
	}
	writeJSON(w, map[string]any{"ok": true, "applied": result.Applied, "receipt": result.Receipt, "grant_id": req.GrantID})
}
func rawOrObject(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage(`{"version":"account-materials-v1"}`)
	}
	return raw
}

// Edit only the selected row as RawMessages; unknown stack/item fields survive.
func (s *server) editGMItem(state json.RawMessage, r gmCommand) (json.RawMessage, error) {
	var doc, inv map[string]json.RawMessage
	if err := json.Unmarshal(state, &doc); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(doc["inventory"], &inv); err != nil {
		return nil, err
	}
	key := r.Container
	special := map[string]json.RawMessage{}
	sp := ""
	if strings.HasPrefix(key, "special:") {
		sp = strings.TrimPrefix(key, "special:")
		if sp != "1" && sp != "7" {
			return nil, fmt.Errorf("不支持该装备容器")
		}
		if err := json.Unmarshal(inv["special_equipment"], &special); err != nil {
			return nil, err
		}
		key = "special_equipment"
	}
	if key != "items" && key != "pet_items" && key != "equipment" && key != "worn" && key != "special_equipment" {
		return nil, fmt.Errorf("无效背包容器")
	}
	raw := inv[key]
	if sp != "" {
		raw = special[sp]
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	found := false
	for i, row := range rows {
		var identity struct {
			Slot     uint16 `json:"slot"`
			Template uint32
		}
		if err := json.Unmarshal(row, &identity); err != nil {
			return nil, err
		}
		if identity.Slot != r.Slot {
			continue
		}
		if identity.Template != r.Template {
			return nil, fmt.Errorf("物品槽位已经改变")
		}
		if found {
			return nil, fmt.Errorf("重复槽位")
		}
		found = true
		if r.Action == "item_delete" {
			if key == "worn" {
				return nil, fmt.Errorf("请先在游戏内卸下装备，再删除")
			}
			rows = append(rows[:i], rows[i+1:]...)
			break
		}
		if key == "items" || key == "pet_items" {
			if r.Amount == 0 {
				return nil, fmt.Errorf("数量必须大于0")
			}
			def, ok := s.admin.Awarder.Catalog.Items[r.Template]
			if !ok {
				return nil, fmt.Errorf("当前PVF缺少物品")
			}
			limit := def.StackLimit
			if limit == 0 {
				limit = s.admin.Awarder.Rules.MissingStackLimit
			}
			if r.Amount > limit {
				return nil, fmt.Errorf("数量超过源堆叠上限%d", limit)
			}
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(row, &fields)
			amountKey := "Amount"
			for k := range fields {
				if strings.EqualFold(k, "amount") {
					amountKey = k
				}
			}
			v, _ := json.Marshal(r.Amount)
			fields[amountKey] = v
			rows[i], _ = json.Marshal(fields)
		} else {
			if r.Equipment == nil {
				return nil, fmt.Errorf("缺少装备打造参数")
			}
			var gear inventory.BagEquipment
			if err := json.Unmarshal(row, &gear); err != nil {
				return nil, err
			}
			updated, err := inventory.EditGMEquipment(s.admin.Awarder.Equipment, gear, *r.Equipment)
			if err != nil {
				return nil, err
			}
			rows[i], err = json.Marshal(updated)
			if err != nil {
				return nil, err
			}
		}
		break
	}
	if !found {
		return nil, fmt.Errorf("物品槽位不存在，请刷新")
	}
	encoded, _ := json.Marshal(rows)
	if sp != "" {
		special[sp] = encoded
		encoded, _ = json.Marshal(special)
	}
	inv[key] = encoded
	doc["inventory"], _ = json.Marshal(inv)
	return json.Marshal(doc)
}
func (s *server) grantGMItem(state json.RawMessage, r gmCommand) (json.RawMessage, []database.MailAsset, error) {
	if _, ok := s.index.Get(r.Template); !ok {
		return nil, nil, fmt.Errorf("当前PVF没有该物品")
	}
	return localgm.GrantItem(s.admin.Awarder, state, localgm.ItemGrant{
		Template: r.Template, Amount: r.Amount, Equipment: r.Equipment, Mail: r.Mail,
	})
}
