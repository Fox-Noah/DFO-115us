package returnsys

import (
	"context"
	"sync"
)

// MemoryRepository 是进程内实现，供测试与未接数据库的环境使用。
// Commit 的去重键撞键即整笔回滚，与存储层的事务语义一致。
type MemoryRepository struct {
	mu      sync.Mutex
	states  map[int64]State
	applied map[int64]map[string]struct{}
	fail    bool
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{states: make(map[int64]State), applied: make(map[int64]map[string]struct{})}
}

// SetFailure 让后续 Commit 失败，用于验证"提交失败不留半完成状态"。
func (r *MemoryRepository) SetFailure(fail bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fail = fail
}

func (r *MemoryRepository) Load(_ context.Context, characterID int64) (State, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	st, ok := r.states[characterID]
	return st, ok, nil
}

func (r *MemoryRepository) Commit(_ context.Context, st State, dedupKeys []string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail {
		return false, context.Canceled
	}
	set, ok := r.applied[st.CharacterID]
	if !ok {
		set = make(map[string]struct{})
		r.applied[st.CharacterID] = set
	}
	for _, k := range dedupKeys {
		if _, dup := set[k]; dup {
			return false, nil
		}
	}
	for _, k := range dedupKeys {
		set[k] = struct{}{}
	}
	r.states[st.CharacterID] = st.normalized()
	return true, nil
}
