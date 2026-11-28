// Package achievement owns the single server-side achievement progress state.
//
// 取证结论（session gf115-20260921-longflow）：
//   - NOTI2168 的每一次 48 字节增量都由服务端已提交的行为产生，客户端上报
//     （CMD409）之后从不跟随 NOTI2168；
//   - 出售（CMD22）推进成就 5502001，一次请求出售 N 件即刻产生 N 条增量
//     （16 件一次 → 值 1..16；2 件一次 → 17,18；随后 1 件一次 → 19..22），
//     增量包先于 CMD22 响应发出；
//   - 完成任务（CMD34）推进成就 1101035（值 2..15，每次紧跟 CMD34 或
//     CMD46+CMD33），增量包同样先于任务响应；
//   - 分解（CMD26，1 次）与拾取（CMD43，39 次）在本批次中没有产生任何
//     NOTI2168，因此默认不映射计数器。
//
// 因此本包是唯一进度所有者：任务、出售、分解、拾取、副本结算只提交领域事件，
// 客户端上报不参与任何奖励或完成判定。
package achievement

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// StateSection is the character state key that holds this domain's progress.
const StateSection = "achievement"

// stateVersion is the persisted layout version. Version 2 adds the
// achievement-book rows (flag/progress/timestamp in insertion order) and the
// reputation level proven by the 20261006-165615 CMD1983/1984 + NOTI2168
// capture; version 1 characters migrate by wrapping each value into a
// flag=1 row.
const stateVersion = 2

// Kind enumerates the domain events other owners may submit.
type Kind string

const (
	KindQuestCompleted Kind = "quest_completed"
	KindItemSold       Kind = "item_sold"
	KindItemDissolved  Kind = "item_dissolved"
	KindItemPickedUp   Kind = "item_picked_up"
	KindDungeonCleared Kind = "dungeon_cleared"
	KindItemExtracted  Kind = "item_extracted"
	KindItemEnchanted  Kind = "item_enchanted"
)

// Event is one already committed domain action submitted by its owner. Key must
// be stable and unique for that action; a repeated submission of the same key
// never advances a counter twice.
type Event struct {
	Kind  Kind
	Key   string
	Count uint32 // units inside the action (sold items, cleared runs...); 0 means one
}

func (e Event) validate() error {
	if e.Kind == "" {
		return errors.New("achievement event requires a kind")
	}
	if e.Key == "" || len(e.Key) > 180 {
		return errors.New("achievement event requires a usable action key")
	}
	return nil
}

// Entry is one achievement counter as reported by NOTI2168. Flag mirrors the
// wire row: 1 while in progress, 2 when the catalogued goal was reached
// (Timestamp then carries the completion time). Increment rows emit the same
// fields; Value keeps its original meaning so existing consumers are
// unchanged.
type Entry struct {
	ID        uint32 `json:"id"`
	Value     uint32 `json:"value"`
	Flag      uint32 `json:"flag,omitempty"`
	Timestamp uint32 `json:"ts,omitempty"`
}

// Row is one achievement-book row inside State: flag 1 = in progress,
// flag 2 = completed (Timestamp is the completion unix time, 0 when the
// completion predates this state layout).
type Row struct {
	Flag      uint32 `json:"flag"`
	Value     uint32 `json:"value"`
	Timestamp uint32 `json:"ts,omitempty"`
}

// State is the committed, server-owned achievement progress of one character.
// Values mirrors Rows[id].Value for existing consumers; Order preserves the
// insertion order the official snapshot emits. RepLevel is the reputation
// level echoed by CMD1984 - a standalone persisted value whose progression
// conditions are not yet proven, so it only changes through explicit writes.
type State struct {
	Version  int               `json:"version"`
	Values   map[uint32]uint32 `json:"values"`
	Rows     map[uint32]Row    `json:"rows,omitempty"`
	Order    []uint32          `json:"order,omitempty"`
	RepLevel uint32            `json:"rep_level,omitempty"`
}

// NewState builds an empty progress state.
func NewState() State {
	return State{Version: stateVersion, Values: map[uint32]uint32{}, Rows: map[uint32]Row{}}
}

// DecodeState reads the achievement section out of a character state blob. A
// missing or absent section is a valid empty state so old characters keep
// working after this domain is introduced. Version-1 sections (values only)
// migrate in memory: every counter becomes a flag=1 row and ids sort into
// insertion order.
func DecodeState(raw json.RawMessage) (State, error) {
	s := NewState()
	if len(raw) == 0 {
		return s, nil
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return s, fmt.Errorf("character state is not an object: %w", e)
	}
	section, ok := fields[StateSection]
	if !ok || len(section) == 0 {
		return s, nil
	}
	if e := json.Unmarshal(section, &s); e != nil {
		return s, fmt.Errorf("unreadable achievement state: %w", e)
	}
	if s.Version != stateVersion && s.Version != 1 {
		return s, fmt.Errorf("unsupported achievement state version %d", s.Version)
	}
	if s.Values == nil {
		s.Values = map[uint32]uint32{}
	}
	if s.Rows == nil {
		s.Rows = map[uint32]Row{}
	}
	if s.Version == 1 {
		ids := make([]uint32, 0, len(s.Values))
		for id := range s.Values {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			s.Rows[id] = Row{Flag: 1, Value: s.Values[id]}
		}
		s.Order = ids
		s.Version = stateVersion
	}
	// Rows is authoritative for the book; keep the Values mirror consistent
	// with it for sections written by older or partial writers.
	for id, r := range s.Rows {
		s.Values[id] = r.Value
	}
	order := s.Order[:0]
	for _, id := range s.Order {
		if _, ok := s.Rows[id]; ok {
			order = append(order, id)
		}
	}
	s.Order = order
	return s, nil
}

// EncodeState writes the achievement section back into a character state blob
// without touching any other domain's section.
func EncodeState(raw json.RawMessage, s State) (json.RawMessage, error) {
	fields := map[string]json.RawMessage{}
	if len(raw) > 0 {
		if e := json.Unmarshal(raw, &fields); e != nil {
			return nil, fmt.Errorf("character state is not an object: %w", e)
		}
	}
	section, e := json.Marshal(s)
	if e != nil {
		return nil, e
	}
	fields[StateSection] = section
	out, e := json.Marshal(fields)
	if e != nil {
		return nil, e
	}
	return out, nil
}

// Value returns the committed value of one achievement.
func (s State) Value(id uint32) uint32 { return s.Values[id] }

// Entries returns every committed counter in insertion order, the order the
// official NOTI2168 snapshot emits.
func (s State) Entries() []Entry {
	out := make([]Entry, 0, len(s.Rows))
	if len(s.Rows) == 0 {
		for id, v := range s.Values {
			out = append(out, Entry{ID: id, Value: v, Flag: 1})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out
	}
	seen := make(map[uint32]bool, len(s.Rows))
	for _, id := range s.Order {
		if r, ok := s.Rows[id]; ok {
			out = append(out, Entry{ID: id, Value: r.Value, Flag: r.Flag, Timestamp: r.Timestamp})
			seen[id] = true
		}
	}
	var rest []uint32
	for id := range s.Rows {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i] < rest[j] })
	for _, id := range rest {
		r := s.Rows[id]
		out = append(out, Entry{ID: id, Value: r.Value, Flag: r.Flag, Timestamp: r.Timestamp})
	}
	return out
}

// GoalResolver resolves an achievement id to its PVF goal; ok=false when the
// achievement is not in the book catalog.
type GoalResolver func(id uint32) (goal uint32, ok bool)

// advance moves every counter this event feeds and returns only the counters
// that actually moved. Counters already at their goal never grow again, so a
// completed achievement cannot report fake progress. goalOf supplies PVF
// goals (nil falls back to the rule's own Goal); now stamps the completion
// time when a row crosses its goal.
func (s *State) advance(rules RuleSet, ev Event, goalOf GoalResolver, now uint32) ([]Entry, error) {
	list := rules[ev.Kind]
	if len(list) == 0 {
		return nil, nil
	}
	units := ev.Count
	if units == 0 {
		units = 1
	}
	if s.Rows == nil {
		s.Rows = map[uint32]Row{}
	}
	// Rows migrated from v1 state or committed before the book catalog knew
	// their goal stay flag=1 forever without help; the first committed write
	// upgrades every stale row that already met its goal to flag=2.
	if goalOf != nil {
		for id, row := range s.Rows {
			if row.Flag >= 2 {
				continue
			}
			if g, ok := goalOf(id); ok && g > 0 && row.Value >= g {
				row.Flag = 2
				s.Rows[id] = row
			}
		}
	}
	var changed []Entry
	for _, r := range list {
		if r.ID == 0 {
			continue
		}
		goal := r.Goal
		if goalOf != nil {
			if g, ok := goalOf(r.ID); ok {
				goal = g
			}
		}
		row := s.Rows[r.ID]
		cur := row.Value
		if row.Flag >= 2 || (goal > 0 && cur >= goal) {
			continue
		}
		next := cur + units
		if next < cur {
			next = ^uint32(0)
		}
		if goal > 0 && next > goal {
			next = goal
		}
		if next == cur {
			continue
		}
		if _, ok := s.Rows[r.ID]; !ok {
			s.Order = append(s.Order, r.ID)
		}
		row.Value = next
		if goal > 0 && next >= goal {
			row.Flag = 2
			row.Timestamp = now
		} else if row.Flag == 0 {
			row.Flag = 1
		}
		s.Rows[r.ID] = row
		s.Values[r.ID] = next
		changed = append(changed, Entry{ID: r.ID, Value: next, Flag: row.Flag, Timestamp: row.Timestamp})
	}
	return changed, nil
}
