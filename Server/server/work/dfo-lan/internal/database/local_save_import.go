package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const legacyEquipmentCollectionTable = "account_adventure_equipment_collection"

// These are domains whose local semantics exceed the original upstream save.
// Missing accounts/characters/adventure containers are supplemented first.
// Existing shared rows remain the owner of their new state; only collection
// registrations are unioned into an existing adventure document.
func localSaveImportTables() []string {
	return []string{
		"accounts", "characters", "account_adventures",
		"character_quests", "character_quest_rewards", "character_quest_repairs", "character_map_clears",
		"character_quest_answers", "character_quest_dependencies", "character_quest_sequence_steps",
		"character_quest_hunt_targets", "character_quest_enemy_deaths", "character_quest_dungeon_objectives",
		"character_sequence_room_clears",
	}
}

// A read-only preview can see a save made before the local schema was installed.
// It still converts the actual source values without creating schema in that file.
func localSaveImportColumns(table string) []sqliteColumn {
	fields := map[string][]string{
		"character_quest_answers":            {"character_id", "quest_id", "answer", "progress_model", "recorded_at"},
		"character_quest_dependencies":       {"character_id", "main_quest", "child_quest"},
		"character_quest_sequence_steps":     {"character_id", "main_quest", "ordinal", "child_quest", "initial", "progress_model", "reward_model"},
		"character_quest_hunt_targets":       {"character_id", "quest_id", "goal", "initial", "remaining"},
		"character_quest_enemy_deaths":       {"character_id", "run_id", "entity", "recorded_at"},
		"character_quest_dungeon_objectives": {"character_id", "run_id", "quest_id", "progress_model", "recorded_at"},
		"character_sequence_room_clears":     {"character_id", "run_id", "main_quest", "child_quest", "map_id", "cleared_at"},
	}
	var out []sqliteColumn
	for _, name := range fields[table] {
		out = append(out, sqliteColumn{Name: name, NotNull: true, HasDflt: name == "recorded_at" || name == "cleared_at"})
	}
	return out
}

func importTableSelected(tables []string, name string) bool {
	if len(tables) == 0 {
		return true
	}
	for _, t := range tables {
		if strings.TrimSpace(t) == name {
			return true
		}
	}
	return false
}

func localSaveImportConflict(table string) string {
	if table == "character_quest_hunt_targets" {
		return ` ON CONFLICT(character_id,quest_id,goal) DO UPDATE SET remaining=MIN(character_quest_hunt_targets.remaining,excluded.remaining) WHERE character_quest_hunt_targets.initial=excluded.initial`
	}
	return " ON CONFLICT DO NOTHING"
}

func importLegacyEquipmentCollection(ctx context.Context, source pgImportSource, tx *sql.Tx, dryRun, merge bool, notes ...*[]string) (int64, error) {
	cols, err := pgTableColumns(ctx, source, legacyEquipmentCollectionTable)
	if err != nil {
		return 0, err
	}
	if len(cols) == 0 {
		return 0, errPGTableAbsent
	}
	if cols["account_id"] == "" || cols["registered"] == "" {
		return 0, fmt.Errorf("%s: missing account_id/registered", legacyEquipmentCollectionTable)
	}
	rows, err := source.Query(ctx, `SELECT account_id,registered FROM account_adventure_equipment_collection ORDER BY account_id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type collection struct {
		account any
		ids     []uint32
	}
	var collections []collection
	var n int64
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return n, err
		}
		account, err := convertPGValue(cols["account_id"], values[0])
		if err != nil {
			return n, err
		}
		registered, err := convertPGValue(cols["registered"], values[1])
		if err != nil {
			return n, err
		}
		raw, ok := registered.([]byte)
		if !ok {
			return n, fmt.Errorf("%s account %v: registered is %T", legacyEquipmentCollectionTable, account, registered)
		}
		var ids []uint32
		if err = json.Unmarshal(raw, &ids); err != nil {
			return n, fmt.Errorf("%s account %v: %w", legacyEquipmentCollectionTable, account, err)
		}
		collections = append(collections, collection{account, ids})
		n++
	}
	if err = rows.Err(); err != nil {
		return n, err
	}
	rows.Close() // pgx cannot issue another query while this result is active.
	for _, collection := range collections {
		account, ids := collection.account, collection.ids
		if dryRun && !merge {
			_, err = mergeEquipmentCollectionDocument([]byte(`{}`), ids)
		} else {
			err = ensureImportedAdventure(ctx, source, tx, account, ids, dryRun, notes...)
		}
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// The source adventure container is preferred over defaults. Existing target
// containers win and are never replaced. A preview reads the source document
// directly when the target does not yet have the row the real import will add.
func ensureImportedAdventure(ctx context.Context, source pgImportSource, tx *sql.Tx, account any, ids []uint32, dryRun bool, notes ...*[]string) error {
	var target []byte
	err := tx.QueryRowContext(ctx, `SELECT data FROM account_adventures WHERE account_id=?`, account).Scan(&target)
	if err == nil {
		return mergeLegacyEquipmentCollection(ctx, tx, account, ids, dryRun)
	}
	if !isNoRows(err) {
		return err
	}
	columns, err := pgTableColumns(ctx, source, "account_adventures")
	if err != nil {
		return err
	}
	if len(columns) > 0 {
		// Full source rows are inserted by the earlier account_adventures pass.
		// Read-only previews use their JSON without writing that missing row.
		rows, err := source.Query(ctx, `SELECT name,level,experience,data,created_at FROM account_adventures WHERE account_id=$1`, account)
		if err != nil {
			return err
		}
		if rows.Next() {
			if len(notes) > 0 {
				*notes[0] = append(*notes[0], fmt.Sprintf("account %v: missing adventure container supplemented from source (existing target state wins)", account))
			}
			values, err := rows.Values()
			rows.Close()
			if err != nil {
				return err
			}
			data, err := convertPGValue(columns["data"], values[3])
			if err != nil {
				return err
			}
			raw, ok := data.([]byte)
			if !ok {
				return fmt.Errorf("source adventure account %v data is %T", account, data)
			}
			merged, err := mergeEquipmentCollectionDocument(raw, ids)
			if !dryRun && err == nil {
				var converted []any
				for i, name := range []string{"name", "level", "experience"} {
					value, convertErr := convertPGValue(columns[name], values[i])
					if convertErr != nil {
						return convertErr
					}
					converted = append(converted, value)
				}
				created, convertErr := convertPGValue(columns["created_at"], values[4])
				if convertErr != nil {
					return convertErr
				}
				_, err = tx.ExecContext(ctx, `INSERT INTO account_adventures(account_id,name,level,experience,data,created_at) VALUES(?,?,?,?,?,?) ON CONFLICT(account_id) DO NOTHING`, account, converted[0], converted[1], converted[2], merged, created)
			}
			return err
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	}
	if len(notes) > 0 {
		*notes[0] = append(*notes[0], fmt.Sprintf("account %v: source and target adventure container absent; create owned-account defaults", account))
	}
	return createDefaultImportedAdventure(ctx, source, tx, account, ids, dryRun)
}

func createDefaultImportedAdventure(ctx context.Context, source pgImportSource, tx *sql.Tx, account any, ids []uint32, dryRun bool) error {
	var owned bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE id=?)`, account).Scan(&owned); err != nil {
		return err
	}
	if !owned && dryRun {
		rows, err := source.Query(ctx, `SELECT username FROM accounts WHERE id=$1`, account)
		if err != nil {
			return err
		}
		owned = rows.Next()
		rows.Close()
	}
	if !owned {
		return fmt.Errorf("equipment collection account %v has no owned account", account)
	}
	var firstName string
	err := tx.QueryRowContext(ctx, `SELECT c.name FROM characters c JOIN accounts a ON a.id=c.account_id WHERE a.id=? AND c.deleted_at IS NULL ORDER BY c.id LIMIT 1`, account).Scan(&firstName)
	if isNoRows(err) && dryRun {
		rows, queryErr := source.Query(ctx, `SELECT c.name FROM characters c JOIN accounts a ON a.id=c.account_id WHERE a.id=$1 AND c.deleted_at IS NULL ORDER BY c.id LIMIT 1`, account)
		if queryErr != nil {
			return queryErr
		}
		if rows.Next() {
			err = rows.Scan(&firstName)
		} else {
			err = sql.ErrNoRows
		}
		rows.Close()
	}
	if err != nil && !isNoRows(err) {
		return err
	}
	data, err := mergeEquipmentCollectionDocument([]byte(`{}`), ids)
	if err != nil {
		return err
	}
	if dryRun {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO account_adventures(account_id,name,data,created_at) SELECT id,?,?,created_at FROM accounts WHERE id=? ON CONFLICT(account_id) DO NOTHING`, adventureName(firstName), data, account)
	return err
}

func pgSourceOnlyTables(ctx context.Context, source pgImportSource, destination []string) ([]string, error) {
	known := map[string]bool{legacyEquipmentCollectionTable: true, "storage_migrations": true}
	for _, table := range destination {
		known[table] = true
	}
	rows, err := source.Query(ctx, `SELECT table_name FROM information_schema.tables WHERE table_schema=current_schema() AND table_type='BASE TABLE' ORDER BY table_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			return nil, err
		}
		if !known[table] {
			out = append(out, table)
		}
	}
	return out, rows.Err()
}

func mergeLegacyEquipmentCollection(ctx context.Context, tx *sql.Tx, account any, ids []uint32, dryRun bool) error {
	if len(ids) == 0 {
		return nil
	}
	var raw []byte
	if err := tx.QueryRowContext(ctx, `SELECT data FROM account_adventures WHERE account_id=?`, account).Scan(&raw); err != nil {
		return fmt.Errorf("equipment collection account %v has no imported adventure: %w", account, err)
	}
	merged, err := mergeEquipmentCollectionDocument(raw, ids)
	if err != nil {
		return fmt.Errorf("equipment collection account %v: %w", account, err)
	}
	if dryRun {
		return nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE account_adventures SET data=? WHERE account_id=?`, merged, account)
	return err
}

func mergeEquipmentCollectionDocument(raw []byte, ids []uint32) ([]byte, error) {
	// Keep unrelated and future fields as raw JSON, instead of round-tripping a
	// fixed struct that could erase fields unknown to this importer.
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil {
		return nil, err
	}
	if document == nil {
		return nil, fmt.Errorf("adventure data is not an object")
	}
	collection := map[string]bool{}
	if saved, ok := document["collection_equipment"]; ok {
		if err := json.Unmarshal(saved, &collection); err != nil {
			return nil, err
		}
		if collection == nil {
			collection = map[string]bool{}
		}
	}
	for _, id := range ids {
		if id == 0 {
			return nil, fmt.Errorf("registered equipment id is zero")
		}
		collection[strconv.FormatUint(uint64(id), 10)] = true
	}
	encoded, err := json.Marshal(collection)
	if err != nil {
		return nil, err
	}
	document["collection_equipment"] = encoded
	return json.Marshal(document)
}
