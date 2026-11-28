package gamedata

import (
	"dfolan/internal/catalog"
	"os"
	"path"
	"strings"
	"testing"
)

// Opt-in local proof uses native LIST bindings without opening player storage.
func TestItemIndexLocalArchive(t *testing.T) {
	p := os.Getenv("DFO_PVF_CORE_TEST_ARCHIVE")
	if p == "" {
		t.Skip("set DFO_PVF_CORE_TEST_ARCHIVE for native source parity")
	}
	s, err := Open(Options{Mode: PVF, ArchivePath: p, ExpectedChecksum: os.Getenv("DFO_PVF_CORE_TEST_SHA256")})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	direct, err := s.ItemIndex("retired-items.index.json")
	if err != nil {
		t.Fatal(err)
	}
	assertNativeItemBindings(t, s, direct)
	joint, err := s.ItemBasics(catalog.ItemBasicOptions{})
	if err != nil {
		t.Fatal(err)
	}
	assertNativeItemBindings(t, s, joint.Index)
	if diff := Compare(direct, joint.Index, 3); diff.Count != 0 {
		t.Fatalf("standalone/joint native LIST and stackable metadata differ: %+v", diff)
	}
	t.Logf("%d native LIST identities and stackable fields agree without a retired JSON projection", len(direct.Items))
}

// Assert every ID/path/kind against raw LIST token pairs, independently of the
// item importer. No generated filenames or historical export define membership.
func assertNativeItemBindings(t *testing.T, s *Source, index catalog.ItemIndex) {
	t.Helper()
	if index.Source.Checksum != s.Snapshot().Checksum {
		t.Fatal("item index is bound to another source")
	}
	seen := map[uint32]bool{}
	for _, kind := range []string{"equipment", "stackable"} {
		script, err := catalog.ResolveScript(s.archive, "list/"+kind+".lst")
		if err != nil {
			t.Fatal(err)
		}
		if index.IndexHashes[script.Path] != script.SHA256 || len(script.Cells)%2 != 0 {
			t.Fatal("item LIST hash or paired token structure differs", script.Path)
		}
		for i := 0; i < len(script.Cells); i += 2 {
			id, file := script.Cells[i], script.Cells[i+1]
			if id.Type != 0 || id.Value < 0 || file.Type != 6 || file.Text == "" {
				t.Fatalf("invalid native LIST pair %s:%d", script.Path, i)
			}
			key := uint32(id.Value)
			if seen[key] {
				t.Fatal("duplicate native item binding", key)
			}
			seen[key] = true
			wantPath := strings.ToLower(strings.ReplaceAll(file.Text, "\\", "/"))
			if !strings.HasPrefix(wantPath, kind+"/") {
				wantPath = path.Join(kind, wantPath)
			}
			wantKind := kind
			if kind == "equipment" && (strings.Contains(wantPath, "/avatar/") || strings.Contains(wantPath, "/at_avatar/")) {
				wantKind = "avatar"
			}
			got, ok := index.Items[key]
			if !ok || got.ID != key || got.Path != wantPath || got.Kind != wantKind {
				t.Fatalf("native LIST binding %d differs: got=%+v want=%s/%s", key, got, wantKind, wantPath)
			}
		}
	}
	if len(index.Items) != len(seen) {
		t.Fatalf("native item scope differs: index=%d LIST=%d", len(index.Items), len(seen))
	}
}
