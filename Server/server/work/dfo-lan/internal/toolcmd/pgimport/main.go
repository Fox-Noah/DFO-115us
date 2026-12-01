// pgimport is the maintenance entry for the one-way PostgreSQL -> SQLite save
// rescue (root AGENTS.md §0.6 item 3, successor of the removed sqliteconvert).
// It runs only by hand, against a live legacy PostgreSQL instance whose DSN is
// read from a dual-engine local.json. Full import creates a new file; --merge-local
// supplements an existing save without replacing its newer shared state.
package pgimport

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"dfolan/internal/database"
)

// legacyLocalConfig is the old dual-engine storage file; only the PG DSN is
// needed here.
type legacyLocalConfig struct {
	PostgresDSN string `json:"postgres_dsn"`
}

func Run() {
	legacy := flag.String("legacy-local", "", "legacy dual-engine runtime/storage/local.json carrying postgres_dsn")
	config := flag.String("config", "", "alias of --legacy-local")
	out := flag.String("out", "", "destination SQLite file (must not exist yet)")
	target := flag.String("target", "", "alias of --out")
	mergeLocal := flag.Bool("merge-local", false, "supplement local quest progress and equipment collection into an existing SQLite save; preserve shared/newer progress")
	dryRun := flag.Bool("dry-run", false, "count source rows without writing")
	tables := flag.String("tables", "", "comma-separated table subset (default: every shared table)")
	flag.Parse()
	if *legacy == "" {
		*legacy = *config
	}
	if *out == "" {
		*out = *target
	}

	if *legacy == "" {
		log.Fatal("--legacy-local is required")
	}
	if *out == "" {
		log.Fatal("--out is required: the converter must be told which new file to write")
	}
	raw, err := os.ReadFile(*legacy)
	if err != nil {
		log.Fatal(err)
	}
	var lc legacyLocalConfig
	if err := json.Unmarshal(raw, &lc); err != nil || lc.PostgresDSN == "" {
		log.Fatal("legacy local.json carries no postgres_dsn")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	opts := database.PostgresImportOptions{DryRun: *dryRun, MergeLocal: *mergeLocal}
	if *tables != "" {
		opts.Tables = strings.Split(*tables, ",")
	}
	report, err := database.ImportPostgresFile(ctx, lc.PostgresDSN, *out, opts)
	if err != nil {
		log.Fatal(err)
	}

	var rows int64
	for _, t := range report.Tables {
		rows += t.Rows
	}
	for _, t := range report.SortedTables() {
		fmt.Printf("%s: %d source rows examined\n", t.Name, t.Rows)
		if !report.DryRun && t.AddedRows > 0 {
			fmt.Printf("  supplemented %d missing rows\n", t.AddedRows)
		}
	}
	for _, t := range report.Skipped {
		fmt.Printf("%s: skipped (no PG table)\n", t)
	}
	for _, t := range report.SourceOnly {
		fmt.Printf("%s: source-only (no conversion; review required)\n", t)
	}
	for _, repair := range report.ContainerRepairs {
		fmt.Println(repair)
	}
	if report.DryRun {
		fmt.Println("dry-run: nothing written")
	} else {
		fmt.Printf("pgimport committed into %s (%d source rows examined)\n", *out, rows)
	}
}
