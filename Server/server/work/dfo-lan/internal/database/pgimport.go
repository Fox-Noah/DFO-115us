package database

// Postgres save rescue (root AGENTS.md §0.6 item 3): a one-way, deliberately-run
// import that reads every shared table from a legacy PostgreSQL instance and
// imports it into a named SQLite file. MergeLocal supplements only mapped local
// progress domains in an existing save. It is an explicit maintenance action;
// nothing here runs at server startup.
//
// The destination is created through the normal Open path first, so it carries
// the full schema, application_id and WAL headers the production engine
// expects. Values are converted per the dialect contract in
// sql/sqlite/migrations/0001_initial.sql (boolean->0/1,
// timestamptz/date->integer microseconds, jsonb/bytea->BLOB, bigint[]->JSON
// BLOB). Unknown types fail loudly rather than guessing a mapping.
//
// Identity columns are inserted with their PG values: SQLite's INTEGER
// PRIMARY KEY AUTOINCREMENT accepts explicit ids and advances sqlite_sequence
// itself, so wire ids and foreign keys keep meaning.

import (
	"context"
	"database/sql"
	"dfolan/internal/savecontract"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// PostgresImportOptions selects the import scope. Tables empty means every
// user table the SQLite schema owns; DryRun counts source rows without writing.
type PostgresImportOptions struct {
	Tables []string
	DryRun bool
	// MergeLocal supplements the explicitly mapped local progress domains in an
	// existing SQLite save. It never replaces shared account/character rows.
	MergeLocal bool
}

// PostgresImportTable is one imported table's row count.
type PostgresImportTable struct {
	Name      string
	Rows      int64
	AddedRows int64
}

// PostgresImportReport is the conversion summary. Skipped lists destination
// tables absent from the PostgreSQL schema (they were left empty - the source
// is older than the destination schema and the conversion cannot claim
// completeness for them).
type PostgresImportReport struct {
	Tables  []PostgresImportTable
	Skipped []string
	// SourceOnly must be reviewed: those source domains have no destination or
	// explicit conversion. They are reported instead of silently discarded.
	SourceOnly       []string
	ContainerRepairs []string
	DryRun           bool
}

// ImportPostgresFile copies a live PostgreSQL save into a new SQLite file at
// dstPath. Full import requires a new file; MergeLocal requires an existing file
// and never copies shared account/character state. DryRun performs source reads
// and conversion without creating or modifying the named destination.
func ImportPostgresFile(ctx context.Context, sourceDSN, dstPath string, opts PostgresImportOptions) (*PostgresImportReport, error) {
	if strings.TrimSpace(sourceDSN) == "" {
		return nil, errors.New("postgres import requires a source DSN")
	}
	dstPath = strings.TrimSpace(dstPath)
	if !filepath.IsAbs(dstPath) {
		return nil, fmt.Errorf("postgres import destination must be an absolute path, got %q", dstPath)
	}
	if _, err := os.Stat(dstPath); err == nil && !opts.MergeLocal {
		return nil, fmt.Errorf("postgres import destination %q already exists; refusing to merge into an existing save", dstPath)
	} else if err != nil && (!os.IsNotExist(err) || opts.MergeLocal) {
		return nil, err
	}

	source, err := pgx.Connect(ctx, sourceDSN)
	if err != nil {
		return nil, fmt.Errorf("postgres source: %w", err)
	}
	defer source.Close(ctx)
	// All source domains must describe the same save, even if the source server
	// is still online. No source DDL or writes are performed by this tool.
	pgTx, err := source.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer pgTx.Rollback(ctx)

	var db *sql.DB
	if opts.DryRun && opts.MergeLocal {
		db, err = sql.Open("sqlite", localImportSQLiteURI(dstPath)+"?mode=ro")
		if err != nil {
			return nil, err
		}
		defer db.Close()
	} else if opts.DryRun {
		// Conversion previews must not leave an empty file at the named target.
		temp, err := os.MkdirTemp("", "dfo-pgimport-preview-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(temp)
		store, err := Open(ctx, Config{Driver: DriverSQLite, SQLitePath: filepath.Join(temp, "preview.sqlite3")})
		if err != nil {
			return nil, err
		}
		defer store.Close()
		db = store.engine.(*sqliteEngine).db
	} else {
		store, err := Open(ctx, Config{Driver: DriverSQLite, SQLitePath: dstPath})
		if err != nil {
			return nil, err
		}
		defer store.Close()
		db = store.engine.(*sqliteEngine).db
	}

	// A dedicated connection pins the foreign_keys pragma to the session that
	// carries the load: it must be off before BEGIN, because an interleaved
	// table order cannot satisfy references it has not written yet.
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return nil, err
	}

	// Every user table the SQLite schema owns; storage_migrations is the
	// engine's own ledger and sqlite_sequence is driver-owned.
	var tables []string
	rows, err := conn.QueryContext(ctx,
		`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name <> 'storage_migrations' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, err
		}
		tables = append(tables, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if opts.MergeLocal {
		tables = localSaveImportTables()
	}
	allSchemaTables := append([]string(nil), tables...)
	if len(opts.Tables) > 0 {
		keep := map[string]bool{}
		for _, t := range opts.Tables {
			keep[strings.TrimSpace(t)] = true
		}
		var sub []string
		for _, t := range tables {
			if keep[t] {
				sub = append(sub, t)
			}
		}
		for name := range keep {
			found := name == legacyEquipmentCollectionTable
			for _, t := range tables {
				if name == t {
					found = true
				}
			}
			if !found {
				return nil, fmt.Errorf("unknown or out-of-scope import table %q", name)
			}
		}
		tables = sub
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			tx.Rollback()
		}
	}()

	report := &PostgresImportReport{DryRun: opts.DryRun}
	if !opts.MergeLocal {
		report.SourceOnly, err = pgSourceOnlyTables(ctx, pgTx, allSchemaTables)
		if err != nil {
			return nil, err
		}
	}
	for _, table := range tables {
		var before int64
		if !opts.DryRun {
			if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+quoteIdent(table)).Scan(&before); err != nil {
				return nil, err
			}
		}
		cols, err := sqliteTableColumns(ctx, tx, table)
		if err != nil {
			return nil, fmt.Errorf("%s: table_info: %w", table, err)
		}
		if len(cols) == 0 {
			if opts.DryRun && opts.MergeLocal {
				cols = localSaveImportColumns(table)
			}
			if len(cols) == 0 {
				return nil, fmt.Errorf("%s: destination schema is absent", table)
			}
		}
		n, err := importPGTable(ctx, pgTx, tx, table, cols, opts.DryRun, opts.MergeLocal)
		if err != nil {
			if errors.Is(err, errPGTableAbsent) {
				report.Skipped = append(report.Skipped, table)
				continue
			}
			return nil, err
		}
		var after int64
		if !opts.DryRun {
			if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+quoteIdent(table)).Scan(&after); err != nil {
				return nil, err
			}
		}
		report.Tables = append(report.Tables, PostgresImportTable{Name: table, Rows: n, AddedRows: after - before})
	}
	if importTableSelected(opts.Tables, legacyEquipmentCollectionTable) {
		n, err := importLegacyEquipmentCollection(ctx, pgTx, tx, opts.DryRun, opts.MergeLocal, &report.ContainerRepairs)
		if errors.Is(err, errPGTableAbsent) {
			report.Skipped = append(report.Skipped, legacyEquipmentCollectionTable)
		} else if err != nil {
			return nil, err
		} else {
			report.Tables = append(report.Tables, PostgresImportTable{Name: legacyEquipmentCollectionTable + " -> account_adventures.data.collection_equipment", Rows: n})
		}
	}
	if err := pgTx.Commit(ctx); err != nil {
		return nil, err
	}
	if !opts.DryRun {
		rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
		if err != nil {
			return nil, err
		}
		if rows.Next() {
			var table, parent string
			var rowID any
			var key int
			err = rows.Scan(&table, &rowID, &parent, &key)
			rows.Close()
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("import has unmatched reference: %s row %v -> %s (key %d)", table, rowID, parent, key)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		committed = true
	}
	return report, nil
}

var errPGTableAbsent = errors.New("absent in PostgreSQL source")

// sqliteColumn describes one destination column for the import.
type sqliteColumn struct {
	Name    string
	NotNull bool
	HasDflt bool
}

// sqliteTableColumns returns the SQLite-side columns in declaration order.
func sqliteTableColumns(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, table string) ([]sqliteColumn, error) {
	rows, err := q.QueryContext(ctx, "PRAGMA table_info("+quoteIdent(table)+")")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []sqliteColumn
	for rows.Next() {
		var cid, nn, pk int
		var name, typ string
		var dflt any
		if err := rows.Scan(&cid, &name, &typ, &nn, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, sqliteColumn{Name: name, NotNull: nn != 0, HasDflt: dflt != nil})
	}
	return cols, rows.Err()
}

// pgTableColumns maps column name -> PostgreSQL data_type for one table.
type pgImportSource interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func pgTableColumns(ctx context.Context, conn pgImportSource, table string) (map[string]string, error) {
	rows, err := conn.Query(ctx,
		`SELECT column_name, data_type FROM information_schema.columns
		 WHERE table_schema = current_schema() AND table_name = $1`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, typ string
		if err := rows.Scan(&name, &typ); err != nil {
			return nil, err
		}
		out[name] = typ
	}
	return out, rows.Err()
}

// importPGTable copies one table inside the caller's transaction. Column
// mapping is by name; absent identity columns get the current save contract.
// Vault identity belongs to the vault policy and is normalized on load. NULLs (or absent
// source columns) anywhere else under NOT NULL fail loudly rather than
// guessing data.
func importPGTable(ctx context.Context, conn pgImportSource, tx *sql.Tx, table string, sqliteCols []sqliteColumn, dryRun, merge bool) (int64, error) {
	pgCols, err := pgTableColumns(ctx, conn, table)
	if err != nil {
		return 0, fmt.Errorf("%s: pg columns: %w", table, err)
	}
	if len(pgCols) == 0 {
		return 0, fmt.Errorf("%s: %w", table, errPGTableAbsent)
	}
	// insertCols is every destination column we write; scanCols is the subset
	// the source can actually return (destination-only columns get a fixed
	// fill value instead).
	type colSpec struct {
		name   string
		pgType string // "" = destination-only column
		fill   any
	}
	var insertCols []colSpec
	for _, c := range sqliteCols {
		if t, ok := pgCols[c.Name]; ok {
			insertCols = append(insertCols, colSpec{name: c.Name, pgType: t})
			continue
		}
		// Destination-only column: a declared default fills it on insert; a
		// NOT NULL column without one needs a decided value or the insert
		// fails. The save-identity columns (config_version/source_version)
		// predate the constraint - the empty string is the accepted legacy
		// marker. The local import writes the current semantic contract instead;
		// vault rows keep a historical marker for policy-aware normalization.
		if !c.NotNull || c.HasDflt {
			continue
		}
		if c.Name != "config_version" && c.Name != "source_version" {
			return 0, fmt.Errorf("%s.%s: NOT NULL column absent in PostgreSQL source", table, c.Name)
		}
		insertCols = append(insertCols, colSpec{name: c.Name, fill: pgImportIdentity(table)})
	}
	var scanIdx []int
	var list, sel []string
	for i, c := range insertCols {
		list = append(list, quoteIdent(c.name))
		if c.pgType != "" {
			sel = append(sel, quoteIdent(c.name))
			scanIdx = append(scanIdx, i)
		}
	}
	if len(sel) == 0 {
		return 0, fmt.Errorf("%s: no shared columns", table)
	}
	rows, err := conn.Query(ctx, "SELECT "+strings.Join(sel, ",")+" FROM "+quoteIdent(table))
	if err != nil {
		return 0, fmt.Errorf("%s: select: %w", table, err)
	}
	defer rows.Close()
	var stmt *sql.Stmt
	if !dryRun {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(insertCols)), ",")
		statement := "INSERT INTO " + quoteIdent(table) + " (" + strings.Join(list, ",") + ") VALUES (" + placeholders + ")"
		if merge {
			statement += localSaveImportConflict(table)
		}
		stmt, err = tx.PrepareContext(ctx, statement)
		if err != nil {
			return 0, fmt.Errorf("%s: prepare: %w", table, err)
		}
		defer stmt.Close()
	}
	var n int64
	for rows.Next() {
		scanned, err := rows.Values()
		if err != nil {
			return n, fmt.Errorf("%s: scan: %w", table, err)
		}
		vals := make([]any, len(insertCols))
		for j, i := range scanIdx {
			c := insertCols[i]
			v, err := convertPGValue(c.pgType, scanned[j])
			if err != nil {
				return n, fmt.Errorf("%s.%s row %d: %w", table, c.name, n+1, err)
			}
			if v == nil && (c.name == "config_version" || c.name == "source_version") {
				// Legacy rows predate the NOT NULL identity column; the
				// empty string is the accepted historical marker.
				v = pgImportIdentity(table)
			}
			vals[i] = v
			if table == "character_quests" && c.name == "progress_model" && vals[i] == "adventure-equipment-registration-remaining-v1" {
				vals[i] = "adventure-equipment-registration-v1"
			}
		}
		for i, c := range insertCols {
			if c.pgType == "" {
				vals[i] = c.fill
			}
		}
		if !dryRun {
			if _, err = stmt.ExecContext(ctx, vals...); err != nil {
				return n, fmt.Errorf("%s: insert row %d: %w", table, n+1, err)
			}
		}
		n++
	}
	if merge && table == "character_quests" && !dryRun {
		// The former and current registration models have identical remaining
		// counters; change only metadata, including rows imported by older tools.
		if _, err := tx.ExecContext(ctx, `UPDATE character_quests SET progress_model='adventure-equipment-registration-v1' WHERE progress_model='adventure-equipment-registration-remaining-v1'`); err != nil {
			return n, err
		}
	}
	return n, rows.Err()
}

// convertPGValue maps one scanned value to its SQLite binding per the dialect
// contract. Unknown types fail loudly rather than guessing a mapping.
func convertPGValue(dataType string, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch dataType {
	case "boolean":
		b, _ := v.(bool)
		if b {
			return int64(1), nil
		}
		return int64(0), nil
	case "timestamp with time zone", "timestamp without time zone", "date":
		t, ok := v.(time.Time)
		if !ok {
			return nil, fmt.Errorf("%s value not time.Time", dataType)
		}
		if dataType == "date" {
			t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		}
		return t.UnixMicro(), nil
	case "jsonb", "json":
		switch b := v.(type) {
		case []byte:
			return b, nil
		case string:
			return []byte(b), nil
		default:
			// pgx may hand back a decoded document (map, slice) or a
			// decoded scalar (float64, bool, ...) instead of the raw
			// text; re-encode so the SQLite column keeps its JSON BLOB.
			return json.Marshal(b)
		}
	case "bytea":
		b, ok := v.([]byte)
		if !ok {
			return nil, fmt.Errorf("bytea value type %T", v)
		}
		return b, nil
	case "smallint", "integer", "bigint", "oid":
		switch n := v.(type) {
		case int16:
			return int64(n), nil
		case int32:
			return int64(n), nil
		case int64:
			return n, nil
		}
		return nil, fmt.Errorf("%s value type %T", dataType, v)
	case "text", "character varying", "character", "name":
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s value type %T", dataType, v)
		}
		return s, nil
	case "real", "double precision", "numeric":
		return v, nil
	}
	if strings.EqualFold(dataType, "ARRAY") || strings.HasSuffix(dataType, "[]") {
		// PostgreSQL arrays persist as a JSON BLOB in the SQLite fork.
		switch a := v.(type) {
		case []int64, []int32, []int16, []string, []any:
			raw, err := json.Marshal(a)
			if err != nil {
				return nil, err
			}
			return raw, nil
		case []byte:
			return a, nil
		}
		return nil, fmt.Errorf("%s value type %T", dataType, v)
	}
	return nil, fmt.Errorf("unmapped PostgreSQL type %s", dataType)
}

func pgImportIdentity(table string) string {
	// Vault policy is a separate contract and is rebased by LoadVaultWithRules.
	if table == "character_vaults" || table == "character_secondary_vaults" {
		return ""
	}
	return savecontract.Identity()
}

// URI encoding is confined to the maintenance tool. The normal server follows
// the upstream SQLite bootstrap and never opens the legacy PostgreSQL source.
func localImportSQLiteURI(path string) string {
	filename := filepath.ToSlash(path)
	if !strings.HasPrefix(filename, "/") {
		filename = "/" + filename
	}
	return (&url.URL{Scheme: "file", Path: filename}).String()
}

// SortedImportTables renders the report in deterministic order for the caller.
func (r *PostgresImportReport) SortedTables() []PostgresImportTable {
	out := append([]PostgresImportTable(nil), r.Tables...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
