package achievement

import (
	"context"
	"dfolan/internal/database"
	"encoding/json"
	"errors"
	"time"
)

func unixNow() uint32 { return uint32(time.Now().Unix()) }

// ProgressStore is the persistence seam this domain needs. *database.Store
// satisfies it through database.Store.CommitAchievement, which owns the
// character row lock and the once-only event key.
type ProgressStore interface {
	CommitAchievement(ctx context.Context, account, characterID int64, version, actionKey string,
		apply func(database.Character) (json.RawMessage, json.RawMessage, error)) (database.Character, bool, error)
}

var _ ProgressStore = (*database.Store)(nil)

// Service is the single achievement progress owner.
type Service struct {
	store  ProgressStore
	rules  RuleSet
	goalOf GoalResolver
	now    func() uint32
}

// NewService installs the default, capture-proven mapping.
func NewService(store ProgressStore) *Service {
	if store == nil {
		return nil
	}
	return &Service{store: store, rules: DefaultRules(), now: unixNow}
}

// SetRules replaces the event-to-counter mapping.
func (s *Service) SetRules(rules RuleSet) {
	if s == nil {
		return
	}
	s.rules = rules.clone()
}

// SetGoals installs the PVF goal resolver used to cap counters and to flip a
// row to flag=2 with a completion timestamp.
func (s *Service) SetGoals(goalOf GoalResolver) {
	if s == nil {
		return
	}
	s.goalOf = goalOf
}

// SetClock replaces the timestamp source (tests).
func (s *Service) SetClock(now func() uint32) {
	if s == nil || now == nil {
		return
	}
	s.now = now
}

// Rules returns a copy of the installed mapping.
func (s *Service) Rules() RuleSet {
	if s == nil {
		return nil
	}
	return s.rules.clone()
}

// ApplyResult is what a caller needs after submitting one domain event.
type ApplyResult struct {
	Role      database.Character // character carrying the committed state
	Changed   []Entry           // counters that actually moved; drives NOTI2168
	Committed bool              // false when this action key was already counted
}

// Apply commits one already successful domain action and returns the counters
// that moved. It is the only entry point other owners use; they never compute
// achievement values themselves.
//
// The action key makes a repeated submission a no-op at the storage level, so a
// duplicated request cannot count twice. When no counter is configured for the
// event kind nothing is written and no counter moves.
func (s *Service) Apply(ctx context.Context, role database.Character, ev Event) (ApplyResult, error) {
	out := ApplyResult{Role: role}
	if s == nil || s.store == nil {
		return out, errors.New("achievement service unavailable")
	}
	if e := ev.validate(); e != nil {
		return out, e
	}
	rules := s.rules
	if len(rules[ev.Kind]) == 0 {
		return out, nil
	}
	var changed []Entry
	saved, committed, e := s.store.CommitAchievement(ctx, role.AccountID, role.ID, role.ConfigVersion, string(ev.Kind)+":"+ev.Key,
		func(c database.Character) (json.RawMessage, json.RawMessage, error) {
			st, e := DecodeState(c.State)
			if e != nil {
				return nil, nil, e
			}
			moved, e := st.advance(rules, ev, s.goalOf, s.now())
			if e != nil {
				return nil, nil, e
			}
			next, e := EncodeState(c.State, st)
			if e != nil {
				return nil, nil, e
			}
			receipt, e := json.Marshal(moved)
			if e != nil {
				return nil, nil, e
			}
			changed = moved
			return next, receipt, nil
		})
	if e != nil {
		return out, e
	}
	return ApplyResult{Role: saved, Changed: changed, Committed: committed}, nil
}

// Snapshot returns every committed counter of a character. Login and reload use
// it to build the whole-progress NOTI2168 from real state only.
func (s *Service) Snapshot(role database.Character) (State, error) {
	if s == nil {
		return NewState(), errors.New("achievement service unavailable")
	}
	return DecodeState(role.State)
}

// Trigger answers CMD409 from server-owned state. The client report is never
// applied: it can only read the authoritative value, so a client cannot talk
// itself into a reward or a completion.
func (s *Service) Trigger(role database.Character, id uint32) (uint32, bool, error) {
	if s == nil {
		return 0, false, errors.New("achievement service unavailable")
	}
	st, e := DecodeState(role.State)
	if e != nil {
		return 0, false, e
	}
	v, ok := st.Values[id]
	if !ok && !s.rules.Knows(id) {
		return 0, false, nil
	}
	return v, true, nil
}
