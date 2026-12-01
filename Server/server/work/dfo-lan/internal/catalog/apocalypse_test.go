package catalog

import (
	"crypto/sha256"
	"dfolan/internal/catalog/pvf"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// fixtureCatalog builds the smallest document the loader accepts, so each test
// can break exactly one invariant.
func fixtureCatalog() *ApocalypseCatalog {
	one := int64(1)
	c := &ApocalypseCatalog{
		Source:      ApocalypseSource,
		SHA256:      ApocalypseChecksum,
		Bytes:       9280,
		Version:     1,
		RecordCount: 2,
		PoolTags:    []string{"[phase info]", "[operation data set]"},
		PhaseClock: []ApocalypsePhase{
			{Phase: 0, Seconds: 90},
			{Phase: 1, Seconds: 300},
			{Phase: 2, Seconds: 300},
			{Phase: 3, Seconds: 300},
			{Phase: 4, Seconds: 600},
			{Phase: 5, Seconds: 600},
		},
		Operations: []ApocalypseOperation{
			{Row: 1, Index: &one, Type: &one, AllowCoin: []int64{-1, 8}},
		},
		Duties: &ApocalypseDuties{
			Source: ApocalypseDutySource,
			SHA256: ApocalypseDutyChecksum,
			Bytes:  1636,
			Records: []pvf.CTPRecord{
				{Index: 0, Name: "[skirmisher info]", Parent: -1},
				{Index: 1, Name: "[gaurdian]", Parent: -1},
			},
		},
		Records: []pvf.CTPRecord{
			{Index: 0, Name: "[phase info]", Parent: -1},
			{Index: 1, Name: "[operation data set]", Parent: -1},
		},
		Trailer: []pvf.CTPColumn{{Name: "[operation data set]", Records: []uint64{1}}},
	}
	for _, phase := range c.PhaseClock {
		c.Records[0].Cells = append(c.Records[0].Cells, pvf.CTPCell{Kind: "float", Float: float64(phase.Phase)}, pvf.CTPCell{Kind: "float", Float: phase.Seconds})
	}
	return c
}

func writeFixture(t *testing.T, doc *ApocalypseCatalog) string {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "apocalypse.json")
	if err = os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestApocalypseCatalogLoads(t *testing.T) {
	cat, err := LoadApocalypseCatalog(writeFixture(t, fixtureCatalog()))
	if err != nil {
		t.Fatalf("fixture must load: %v", err)
	}
	if got := cat.PhaseDurations(); len(got) != 6 || got[0] != 90 || got[5] != 600 {
		t.Fatalf("phase durations %v", got)
	}
	if got := cat.TotalSeconds(); got != 90+300+300+300+600+600 {
		t.Fatalf("total seconds %g", got)
	}
	if s, ok := cat.PhaseSeconds(4); !ok || s != 600 {
		t.Fatalf("phase 4 = %g, %v", s, ok)
	}
	if _, ok := cat.PhaseSeconds(9); ok {
		t.Fatal("phase 9 must not exist")
	}
	op := cat.Operation(1)
	if op == nil {
		t.Fatal("operation 1 must exist")
	}
	if !op.AllowsCoin() {
		t.Fatal("operation 1 carries [allow coin]")
	}
	if cat.Operation(2) != nil {
		t.Fatal("operation 2 is not declared")
	}
	// Absence is not "deny": an undeclared block simply has no column.
	absent := ApocalypseOperation{}
	if absent.AllowsCoin() {
		t.Fatal("a block without the column must not report allow coin")
	}
	if names := cat.Duties.DutyNames(); len(names) != 2 {
		t.Fatalf("duty names %v", names)
	}
}

func TestApocalypseCatalogRejections(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ApocalypseCatalog)
	}{
		{"wrong source", func(c *ApocalypseCatalog) { c.Source = "contents/other.ctp" }},
		{"wrong checksum", func(c *ApocalypseCatalog) { c.SHA256 = "00" }},
		{"wrong version", func(c *ApocalypseCatalog) { c.Version = 2 }},
		{"record count lies", func(c *ApocalypseCatalog) { c.RecordCount = 5 }},
		{"no clock", func(c *ApocalypseCatalog) { c.PhaseClock = nil }},
		{"zero duration", func(c *ApocalypseCatalog) { c.PhaseClock[0].Seconds = 0 }},
		{"phases out of order", func(c *ApocalypseCatalog) { c.PhaseClock[1].Phase = 0 }},
		{"no operation", func(c *ApocalypseCatalog) { c.Operations = nil }},
		{"no duties", func(c *ApocalypseCatalog) { c.Duties = nil }},
		{"duty checksum", func(c *ApocalypseCatalog) { c.Duties.SHA256 = "00" }},
		{"clock differs from records", func(c *ApocalypseCatalog) { c.PhaseClock[0].Seconds++ }},
		{"operation trailer wrong row", func(c *ApocalypseCatalog) { c.Trailer[0].Records[0] = 0 }},
		{"duty trailer wrong row", func(c *ApocalypseCatalog) {
			c.Duties.Trailer = []pvf.CTPColumn{{Name: "[gaurdian]", Records: []uint64{99}}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := fixtureCatalog()
			tc.mutate(doc)
			if _, err := LoadApocalypseCatalog(writeFixture(t, doc)); err == nil {
				t.Fatal("expected a load error")
			}
		})
	}
}

// The committed historical fixture still demonstrates its own decoded shape.
func TestCommittedApocalypseConfig(t *testing.T) {
	path := filepath.Join("..", "..", "configs", "apocalypse.generated.json")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("generated config not present: %v", err)
	}
	cat, err := LoadApocalypseCatalog(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.PhaseClock) != 6 {
		t.Fatalf("committed clock has %d phases", len(cat.PhaseClock))
	}
	if len(cat.Operations) != 4 {
		t.Fatalf("committed table has %d operations", len(cat.Operations))
	}
	// Exactly one of the four release operations configures [allow coin]; the
	// other three must report absence rather than a zeroed column.
	configured := 0
	for i := range cat.Operations {
		if cat.Operations[i].AllowsCoin() {
			configured++
		}
	}
	if configured != 1 {
		t.Fatalf("%d operations configure [allow coin], want 1", configured)
	}
	if cat.Duties == nil || len(cat.Duties.Records) != 14 {
		t.Fatalf("committed duty table has %d records", len(cat.Duties.Records))
	}
}

func TestApocalypseCatalogAcceptsCurrentContentChanges(t *testing.T) {
	c := fixtureCatalog()
	c.SHA256 = "1111111111111111111111111111111111111111111111111111111111111111"
	c.Duties.SHA256 = "2222222222222222222222222222222222222222222222222222222222222222"
	c.PhaseClock[0].Seconds = 123
	c.Records[0].Cells[1].Float = 123
	fame := int64(5678)
	c.Operations[0].RecommendFame = &fame
	loaded, err := LoadApocalypseCatalog(writeFixture(t, c))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.PhaseClock[0].Seconds != 123 || *loaded.Operation(1).RecommendFame != fame || loaded.Duties.SHA256 != c.Duties.SHA256 {
		t.Fatal("current clock, fame or duty provenance was replaced")
	}
}

func TestApocalypseNativeCurrentSourceClosure(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("local archive not configured")
	}
	a, err := OpenTestArchiveCached(path, "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := ImportApocalypse(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []struct{ path, digest string }{{c.Source, c.SHA256}, {c.Duties.Source, c.Duties.SHA256}} {
		raw, err := a.ReadRaw(source.path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != source.digest {
			t.Fatalf("current source digest not retained: %s", source.path)
		}
	}
	table, err := a.CTP(ApocalypseSource)
	if err != nil {
		t.Fatal(err)
	}
	phase := table.RecordsOf("[phase info]")[0].Floats()
	if len(phase) != 2*len(c.PhaseClock) {
		t.Fatal("current phase row shape changed")
	}
	for i, p := range c.PhaseClock {
		if phase[2*i] != float64(p.Phase) || phase[2*i+1] != p.Seconds {
			t.Fatalf("phase %d differs from current CTP", i)
		}
	}
	for _, op := range c.Operations {
		for _, row := range table.Records {
			if row.Parent != op.Row || row.Name != "[reward data]" {
				continue
			}
			values := row.Floats()
			if op.Reward == nil || len(values) != len(op.Reward.Values) {
				t.Fatalf("operation %d reward shape lost", op.Row)
			}
			for i, value := range values {
				if value != op.Reward.Values[i] {
					t.Fatalf("operation %d reward field %d differs from source", op.Row, i)
				}
			}
		}
	}
}
