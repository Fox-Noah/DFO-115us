package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"dfolan/internal/returnsys"
	"dfolan/internal/savecontract"
	"github.com/jackc/pgx/v5"
)

// A small PG query fixture lets the real conversion and INSERT code run against
// the actual SQLite schema without starting a source or production server.
type localImportPGFixture struct {
	table   string
	columns []string
	types   []string
	rows    [][]any
}
type localImportPGRows struct {
	pgx.Rows
	values [][]any
	at     int
}

func (r *localImportPGRows) Close()                 {}
func (r *localImportPGRows) Err() error             { return nil }
func (r *localImportPGRows) Next() bool             { r.at++; return r.at < len(r.values) }
func (r *localImportPGRows) Values() ([]any, error) { return r.values[r.at], nil }
func (r *localImportPGRows) Scan(dst ...any) error {
	for i, d := range dst {
		switch p := d.(type) {
		case *string:
			*p = r.values[r.at][i].(string)
		default:
			return fmt.Errorf("unsupported fixture scan %T", d)
		}
	}
	return nil
}
func (f localImportPGFixture) Query(_ context.Context, q string, args ...any) (pgx.Rows, error) {
	if strings.Contains(q, "information_schema.columns") {
		var rows [][]any
		if args[0] == f.table {
			for i, name := range f.columns {
				rows = append(rows, []any{name, f.types[i]})
			}
		}
		return &localImportPGRows{values: rows, at: -1}, nil
	}
	if !strings.Contains(q, quoteIdent(f.table)) && !strings.Contains(q, "FROM "+f.table) {
		return nil, fmt.Errorf("unexpected fixture query: %s", q)
	}
	selection := strings.TrimPrefix(strings.Split(q, " FROM ")[0], "SELECT ")
	var projected [][]any
	for _, row := range f.rows {
		var values []any
		for _, name := range strings.Split(selection, ",") {
			name = strings.Trim(strings.TrimSpace(name), `"`)
			found := false
			for i, column := range f.columns {
				if name == column {
					values = append(values, row[i])
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("fixture unknown projection %s", name)
			}
		}
		projected = append(projected, values)
	}
	return &localImportPGRows{values: projected, at: -1}, nil
}

func TestLocalSaveImportMissingAdventureContainers(t *testing.T) {
	for _, hasSource := range []bool{true, false} {
		t.Run(fmt.Sprintf("source=%v", hasSource), func(t *testing.T) {
			s, ctx := sqlcTestStore(t)
			db := s.engine.(*sqliteEngine).db
			account, err := s.DevelopmentAccount(ctx, "missing-adventure")
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.CreateCharacter(ctx, Character{AccountID: account, Name: "Owner", Request: []byte("owner"), ConfigVersion: savecontract.Identity(), State: []byte(`{"level":115}`)}, 24)
			if err != nil {
				t.Fatal(err)
			}
			source := localImportPGFixture{table: "absent"}
			if hasSource {
				source = localImportPGFixture{"account_adventures", []string{"account_id", "name", "level", "experience", "data", "created_at"}, []string{"bigint", "text", "integer", "bigint", "jsonb", "timestamp with time zone"}, [][]any{{account, "OldGroup", int32(4), int64(99), map[string]any{"points": []int{1, 2, 3, 4, 5}, "future": "keep"}, time.Unix(123, 0)}}}
			}
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if err = ensureImportedAdventure(ctx, source, tx, account, []uint32{77}, true); err != nil {
				t.Fatal(err)
			}
			var count int
			if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM account_adventures WHERE account_id=?`, account).Scan(&count); err != nil || count != 0 {
				t.Fatalf("preview created container: %d %v", count, err)
			}
			if err = ensureImportedAdventure(ctx, source, tx, account, []uint32{77}, false); err != nil {
				t.Fatal(err)
			}
			var name string
			var level, experience int64
			var raw []byte
			if err = tx.QueryRowContext(ctx, `SELECT name,level,experience,data FROM account_adventures WHERE account_id=?`, account).Scan(&name, &level, &experience, &raw); err != nil {
				t.Fatal(err)
			}
			if hasSource {
				if name != "OldGroup" || level != 4 || experience != 99 || !sameJSON(t, raw, json.RawMessage(`{"points":[1,2,3,4,5],"future":"keep","collection_equipment":{"77":true}}`)) {
					t.Fatalf("source container not preserved: %s %d %d %s", name, level, experience, raw)
				}
			} else {
				if name != "Owner" || level != 1 || experience != 0 {
					t.Fatalf("defaults changed: %s %d %d", name, level, experience)
				}
			}
			if _, err = tx.ExecContext(ctx, `UPDATE account_adventures SET name='NewGroup',level=30,experience=888 WHERE account_id=?`, account); err != nil {
				t.Fatal(err)
			}
			if err = ensureImportedAdventure(ctx, source, tx, account, []uint32{88}, false); err != nil {
				t.Fatal(err)
			}
			if err = tx.QueryRowContext(ctx, `SELECT name,level,experience FROM account_adventures WHERE account_id=?`, account).Scan(&name, &level, &experience); err != nil || name != "NewGroup" || level != 30 || experience != 888 {
				t.Fatalf("new progress overwritten: %s %d %d %v", name, level, experience, err)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLocalSaveImportRegistrationModelPreservesRemaining(t *testing.T) {
	s, ctx := sqlcTestStore(t)
	db := s.engine.(*sqliteEngine).db
	account, err := s.DevelopmentAccount(ctx, "model")
	if err != nil {
		t.Fatal(err)
	}
	role, err := s.CreateCharacter(ctx, Character{AccountID: account, Name: "Model", Request: []byte("model"), ConfigVersion: savecontract.Identity(), State: []byte(`{"level":115}`)}, 24)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO character_quests(character_id,quest_id,status,progress,config_version,progress_model) VALUES(?,100,'completed',0,?,'adventure-equipment-registration-remaining-v1')`, role.ID, savecontract.Identity()); err != nil {
		t.Fatal(err)
	}
	f := localImportPGFixture{"character_quests", []string{"character_id", "quest_id", "status", "progress", "progress_model"}, []string{"bigint", "integer", "text", "bigint", "text"}, [][]any{{role.ID, int32(101), "accepted", int64(1), "adventure-equipment-registration-remaining-v1"}}}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	cols, err := sqliteTableColumns(ctx, tx, f.table)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = importPGTable(ctx, f, tx, f.table, cols, false, true); err != nil {
		t.Fatal(err)
	}
	for _, qid := range []int{100, 101} {
		var status, model string
		var progress int64
		if err = tx.QueryRowContext(ctx, `SELECT status,progress,progress_model FROM character_quests WHERE character_id=? AND quest_id=?`, role.ID, qid).Scan(&status, &progress, &model); err != nil || model != "adventure-equipment-registration-v1" {
			t.Fatalf("model not normalized %s %v", model, err)
		}
		if qid == 100 && (status != "completed" || progress != 0) {
			t.Fatal("completed registration reopened")
		}
		if qid == 101 && (status != "accepted" || progress != 1) {
			t.Fatal("remaining progress changed")
		}
	}
}

func TestLocalSaveImportPreservesNewProgressAndDomains(t *testing.T) {
	s, ctx := sqlcTestStore(t)
	db := s.engine.(*sqliteEngine).db
	account, err := s.DevelopmentAccount(ctx, "local-import")
	if err != nil {
		t.Fatal(err)
	}
	role, err := s.CreateCharacter(ctx, Character{AccountID: account, Name: "Save", Request: []byte("save"), ConfigVersion: savecontract.Identity(), State: []byte(`{"level":115,"gold":456}`)}, 24)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO account_adventures(account_id,name,data) VALUES(?,?,?)`, account, "Import", []byte(`{"points":[10,20,30,40,50],"future":{"keep":true},"collection_equipment":{"8":true}}`)); err != nil {
		t.Fatal(err)
	}
	for _, q := range []int{100, 101} {
		if _, err = db.ExecContext(ctx, `INSERT INTO character_quests(character_id,quest_id,status,progress,config_version,progress_model) VALUES(?,?,'completed',0,?,'new-progress')`, role.ID, q, savecontract.Identity()); err != nil {
			t.Fatal(err)
		}
	}
	fixtures := []localImportPGFixture{
		{"character_quests", []string{"character_id", "quest_id", "status", "progress", "progress_model"}, []string{"bigint", "integer", "text", "bigint", "text"}, [][]any{{role.ID, int32(100), "accepted", int64(10), "old-progress"}}},
		{"character_quest_rewards", []string{"character_id", "quest_id", "model", "receipt"}, []string{"bigint", "integer", "text", "jsonb"}, [][]any{{role.ID, int32(100), "reward-model", map[string]any{"gold": 7}}}},
		{"character_quest_repairs", []string{"character_id", "quest_id", "reason", "before_state", "after_state"}, []string{"bigint", "integer", "text", "jsonb", "jsonb"}, [][]any{{role.ID, int32(100), "old-repair", map[string]any{"progress": 0}, map[string]any{"progress": 1}}}},
		{"character_map_clears", []string{"character_id", "run_id", "map_id"}, []string{"bigint", "text", "bigint"}, [][]any{{role.ID, "run", int64(1234)}}},
		{"character_quest_answers", []string{"character_id", "quest_id", "answer", "progress_model", "recorded_at"}, []string{"bigint", "integer", "integer", "text", "timestamp with time zone"}, [][]any{{role.ID, int32(100), int32(3), "question-choice-v1:3", time.Unix(123, 0)}}},
		{"character_quest_dependencies", []string{"character_id", "main_quest", "child_quest"}, []string{"bigint", "integer", "integer"}, [][]any{{role.ID, int32(100), int32(101)}}},
		{"character_quest_sequence_steps", []string{"character_id", "main_quest", "ordinal", "child_quest", "initial", "progress_model", "reward_model"}, []string{"bigint", "integer", "integer", "integer", "bigint", "text", "text"}, [][]any{{role.ID, int32(100), int32(0), int32(101), int64(513), "seek-items-and-meet-npc-remaining-v1", "reward-model"}}},
		{"character_quest_hunt_targets", []string{"character_id", "quest_id", "goal", "initial", "remaining"}, []string{"bigint", "integer", "integer", "bigint", "bigint"}, [][]any{{role.ID, int32(100), int32(0), int64(10), int64(7)}}},
		{"character_quest_enemy_deaths", []string{"character_id", "run_id", "entity"}, []string{"bigint", "text", "integer"}, [][]any{{role.ID, "run", int32(4)}}},
		{"character_quest_dungeon_objectives", []string{"character_id", "run_id", "quest_id", "progress_model"}, []string{"bigint", "text", "integer", "text"}, [][]any{{role.ID, "run", int32(100), "clear-model"}}},
		{"character_sequence_room_clears", []string{"character_id", "run_id", "main_quest", "child_quest", "map_id"}, []string{"bigint", "text", "integer", "integer", "bigint"}, [][]any{{role.ID, "run", int32(100), int32(101), int64(1234)}}},
	}
	importOnce := func() {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		for _, f := range fixtures {
			cols, err := sqliteTableColumns(ctx, tx, f.table)
			if err != nil {
				t.Fatal(err)
			}
			if n, err := importPGTable(ctx, f, tx, f.table, cols, false, true); err != nil || n != 1 {
				t.Fatalf("import %s rows=%d err=%v", f.table, n, err)
			}
		}
		if err := mergeLegacyEquipmentCollection(ctx, tx, account, []uint32{7, 7}, false); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	importOnce()
	if _, err = db.ExecContext(ctx, `UPDATE character_quest_hunt_targets SET remaining=3 WHERE character_id=?`, role.ID); err != nil {
		t.Fatal(err)
	}
	importOnce()
	var status, model string
	var progress, remaining int64
	if err = db.QueryRowContext(ctx, `SELECT status,progress,progress_model FROM character_quests WHERE character_id=? AND quest_id=100`, role.ID).Scan(&status, &progress, &model); err != nil || status != "completed" || progress != 0 || model != "new-progress" {
		t.Fatalf("new quest overwritten: %s %d %s %v", status, progress, model, err)
	}
	if err = db.QueryRowContext(ctx, `SELECT remaining FROM character_quest_hunt_targets WHERE character_id=?`, role.ID).Scan(&remaining); err != nil || remaining != 3 {
		t.Fatalf("hunt regressed: %d %v", remaining, err)
	}
	for _, f := range fixtures[1:] {
		var count int
		if err = db.QueryRowContext(ctx, `SELECT count(*) FROM `+quoteIdent(f.table)+` WHERE character_id=?`, role.ID).Scan(&count); err != nil || count != 1 {
			t.Fatalf("domain %s: %d %v", f.table, count, err)
		}
	}
	var raw []byte
	if err = db.QueryRowContext(ctx, `SELECT data FROM account_adventures WHERE account_id=?`, account).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !sameJSON(t, raw, json.RawMessage(`{"points":[10,20,30,40,50],"future":{"keep":true},"collection_equipment":{"7":true,"8":true}}`)) {
		t.Fatalf("adventure state lost: %s", raw)
	}
	registered, err := s.AdventureCollectionEquipment(ctx, account, role.ID)
	if err != nil || !registered[7] || !registered[8] {
		t.Fatalf("actual collection reader cannot see import: %v %v", registered, err)
	}
}

func TestLocalSaveImportArrayAndIdentityConversion(t *testing.T) {
	for _, typ := range []string{"ARRAY", "bigint[]"} {
		got, err := convertPGValue(typ, []any{int64(9), int32(8)})
		if err != nil || string(got.([]byte)) != "[9,8]" {
			t.Fatalf("array %s: %v %v", typ, got, err)
		}
	}
	if pgImportIdentity("character_quests") != savecontract.Identity() || pgImportIdentity("character_vaults") != "" {
		t.Fatal("mixed save and vault contracts")
	}
	if _, err := mergeEquipmentCollectionDocument([]byte(`{"future":123}`), []uint32{0}); err == nil {
		t.Fatal("zero registration accepted")
	}
}

func TestLocalSaveImportCollectionPreviewDoesNotWrite(t *testing.T) {
	s, ctx := sqlcTestStore(t)
	db := s.engine.(*sqliteEngine).db
	account, err := s.DevelopmentAccount(ctx, "preview")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO account_adventures(account_id,name,data) VALUES(?,?,?)`, account, "Preview", []byte(`{"future":"keep"}`)); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = mergeLegacyEquipmentCollection(ctx, tx, account, []uint32{777}, true); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err = tx.QueryRowContext(ctx, `SELECT data FROM account_adventures WHERE account_id=?`, account).Scan(&raw); err != nil || !sameJSON(t, raw, json.RawMessage(`{"future":"keep"}`)) {
		t.Fatalf("preview wrote: %s %v", raw, err)
	}
}

func TestLocalSaveImportBusinessRepositoriesUseSQLiteTransactions(t *testing.T) {
	s, ctx := sqlcTestStore(t)
	account, err := s.DevelopmentAccount(ctx, "local-repositories")
	if err != nil {
		t.Fatal(err)
	}
	role, err := s.CreateCharacter(ctx, Character{AccountID: account, Name: "Repositories", Request: []byte("repositories"), ConfigVersion: savecontract.Identity(), State: []byte(`{"level":115,"gold":456}`)}, 24)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	apply := func(Character) (json.RawMessage, json.RawMessage, error) {
		calls++
		return json.RawMessage(`{"level":115,"gold":456,"achievement":{"count":1}}`), json.RawMessage(`{"count":1}`), nil
	}
	for i := 0; i < 2; i++ {
		updated, changed, err := s.CommitAchievement(ctx, account, role.ID, savecontract.Identity(), "save-import-probe", apply)
		if err != nil || changed != (i == 0) || updated.ConfigVersion != savecontract.Identity() {
			t.Fatalf("achievement changed=%v role=%+v err=%v", changed, updated, err)
		}
	}
	if calls != 1 {
		t.Fatalf("achievement replay applied %d callbacks", calls)
	}
	receipt, err := s.AchievementEventReceipt(ctx, account, role.ID, "save-import-probe")
	if err != nil || !sameJSON(t, receipt, json.RawMessage(`{"count":1}`)) {
		t.Fatalf("achievement receipt %s %v", receipt, err)
	}
	repository := s.ReturnSystemRepository(account)
	state := returnsys.State{CharacterID: role.ID, Eligible: true, Version: 1, SeasonID: 2}
	if changed, err := repository.Commit(ctx, state, []string{"save-import-probe"}); err != nil || !changed {
		t.Fatalf("returnsystem commit %v %v", changed, err)
	}
	state.Version = 9
	if changed, err := repository.Commit(ctx, state, []string{"save-import-probe"}); err != nil || changed {
		t.Fatalf("returnsystem replay %v %v", changed, err)
	}
	loaded, found, err := repository.Load(ctx, role.ID)
	if err != nil || !found || loaded.Version != 1 || loaded.SeasonID != 2 || !loaded.Eligible {
		t.Fatalf("returnsystem replay overwrote state %+v found=%v err=%v", loaded, found, err)
	}
	if _, err := s.ReturnSystemRepository(account+1).Commit(ctx, state, []string{"foreign"}); err == nil {
		t.Fatal("returnsystem accepted a foreign owner")
	}
}

func TestLocalSaveImportCollectionCommitsObjectivesAtomically(t *testing.T) {
	s, ctx := sqlcTestStore(t)
	db := s.engine.(*sqliteEngine).db
	account, err := s.DevelopmentAccount(ctx, "collection-atomic")
	if err != nil {
		t.Fatal(err)
	}
	role, err := s.CreateCharacter(ctx, Character{AccountID: account, Name: "Collection", Request: []byte("collection"), ConfigVersion: savecontract.Identity(), State: []byte(`{"level":115,"gold":456}`)}, 24)
	if err != nil {
		t.Fatal(err)
	}
	for _, qid := range []int{100, 101} {
		if _, err = db.ExecContext(ctx, `INSERT INTO character_quests(character_id,quest_id,status,progress,config_version,progress_model) VALUES(?,?,'accepted',1,?,'adventure-equipment-registration-v1')`, role.ID, qid, savecontract.Identity()); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	apply := func(tx *Tx, r Character, p *AccountAdventure) (json.RawMessage, json.RawMessage, error) {
		calls++
		open, err := tx.AdventureCollectionQuestOpen(ctx, 100, 0)
		if err != nil || !open {
			return nil, nil, fmt.Errorf("open=%v err=%v", open, err)
		}
		if p.Data.CollectionEquipment == nil {
			p.Data.CollectionEquipment = map[uint32]bool{}
		}
		p.Data.CollectionEquipment[7] = true
		if err = tx.CompleteAdventureCollectionObjectives(ctx, p.Data.CollectionEquipment, []AdventureCollectionObjective{{Quest: 100, Item: 7}}, "adventure-equipment-registration-v1"); err != nil {
			return nil, nil, err
		}
		return r.State, json.RawMessage(`{"registered":7}`), nil
	}
	for i := 0; i < 2; i++ {
		if _, _, _, err = s.CommitAdventureTx(ctx, account, role.ID, "collection-atomic", apply); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("duplicate registration callback: %d", calls)
	}
	_, _, _, err = s.CommitAdventureTx(ctx, account, role.ID, "collection-failed", func(tx *Tx, r Character, p *AccountAdventure) (json.RawMessage, json.RawMessage, error) {
		p.Data.CollectionEquipment[8] = true
		if err := tx.CompleteAdventureCollectionObjectives(ctx, p.Data.CollectionEquipment, []AdventureCollectionObjective{{Quest: 101, Item: 8}}, "adventure-equipment-registration-v1"); err != nil {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("fixture failure")
	})
	if err == nil {
		t.Fatal("failed registration committed")
	}
	registered, err := s.AdventureCollectionEquipment(ctx, account, role.ID)
	if err != nil || !registered[7] || registered[8] {
		t.Fatalf("collection transaction %v %v", registered, err)
	}
	for _, qid := range []int{100, 101} {
		var progress int64
		if err = db.QueryRowContext(ctx, `SELECT progress FROM character_quests WHERE character_id=? AND quest_id=?`, role.ID, qid).Scan(&progress); err != nil {
			t.Fatal(err)
		}
		if qid == 100 && progress != 0 || qid == 101 && progress != 1 {
			t.Fatalf("objective not atomic q=%d remaining=%d", qid, progress)
		}
	}
}
