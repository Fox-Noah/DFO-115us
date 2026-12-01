package database

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// migrationEntryPoint matches the startup migration runners on Store.
var migrationEntryPoint = regexp.MustCompile(`(?ms)^func \(s \*Store\) (Migrate\w*)\(ctx context\.Context\) error \{(.*?)\n\}`)

// rawConnectionUse are the ways a runner could reach the driver directly instead of going
// through the engine-neutral seam.
var rawConnectionUse = regexp.MustCompile(`rawPool|s\.db|pool\.Exec|pool\.Query|DiagnosticExec|Begin\(ctx\)`)

// Startup migration entry points must stay engine-neutral. Every section runner goes
// through execMigration, which SQLite turns into a no-op because its schema is applied
// whole at Open; a new runner that reaches for the PostgreSQL pool directly would instead
// fail at SQLite startup, and only there - which is late and confusing.
//
// Historical save-data repairs are owned by the explicit root BAT.
func TestEveryMigrationEntryPointIsEngineNeutral(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	var checked int
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		for _, match := range migrationEntryPoint.FindAllStringSubmatch(string(source), -1) {
			name, body := match[1], match[2]
			checked++
			funnels := strings.Contains(body, "execMigration")
			usesQueries := strings.Contains(body, "s.queries.")
			if !funnels && !usesQueries {
				t.Errorf("%s (%s) neither funnels through execMigration nor uses generated queries; "+
					"on SQLite it would run PostgreSQL SQL at startup", name, filepath.Base(path))
				continue
			}
			if !funnels && rawConnectionUse.MatchString(body) {
				t.Errorf("%s (%s) reaches the driver directly: %s", name, filepath.Base(path),
					rawConnectionUse.FindString(body))
			}
		}
	}
	// A guard against the extraction silently matching nothing and passing vacuously.
	if checked < 30 {
		t.Fatalf("only %d migration entry points were found; the signature has changed", checked)
	}
}
