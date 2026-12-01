package character

import (
	"crypto/sha256"
	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"testing"
)

// All learning fields, source identities and runtime details are checked;
// a same-count projection is insufficient evidence for deleting exports.
func TestNativeLearningCurrentArchiveCompleteDetails(t *testing.T) {
	path := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if path == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for complete native skill details")
	}
	a, err := pvf.OpenReadOnly(pvf.Options{Path: path, MaxBytes: 1024 * 1024 * 1024, ClientDir: os.Getenv("DFO_CLIENT_DIR")}, os.Getenv("DFO_PVF_CORE_TEST_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	chars, err := catalog.ImportCharacters(a)
	if err != nil {
		t.Fatal(err)
	}
	eager, err := ImportLearningCatalog(a, chars)
	if err != nil {
		t.Fatal(err)
	}
	lazy, err := ImportLearningCatalog(a, chars)
	if err != nil {
		t.Fatal(err)
	}
	if err = lazy.EnableRuntimeDetails(a); err != nil {
		t.Fatal(err)
	}
	defer lazy.Close()
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	rows := append([]LearningDefinition(nil), eager.Rows...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Job != rows[j].Job {
			return rows[i].Job < rows[j].Job
		}
		return rows[i].ID < rows[j].ID
	})
	if len(rows) != 3224 {
		t.Fatalf("native skills: %d", len(rows))
	}
	actual := make([]LearningDefinition, 0, len(rows))
	for _, want := range rows {
		if _, ok := chars.Professions[want.Job]; !ok || want.ID == 0 || want.Path == "" || len(want.SHA256) != 64 {
			t.Fatalf("invalid current skill identity: %d/%d %q", want.Job, want.ID, want.Path)
		}
		if values, exists := want.Fields["[required level]"]; exists {
			levels := want.Ints("[required level]")
			if len(values) != 1 || len(levels) != 1 || levels[0] < 0 || levels[0] > 115 {
				t.Fatalf("invalid current required level: %d/%d %+v", want.Job, want.ID, values)
			}
		}
		got, ok, err := lazy.Definition(want.Job, want.ID)
		if err != nil || !ok || !reflect.DeepEqual(got, want) {
			t.Fatalf("native detail %d/%d differs: found=%t error=%v", want.Job, want.ID, ok, err)
		}
		actual = append(actual, got)
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	projected, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(projected) != sha256.Sum256(raw) {
		t.Fatal("complete current native learning content differs after source close")
	}

	t.Logf("%d complete current native skill definitions and details unchanged after parent source close; source=%s", len(rows), eager.Source.Checksum)
}
