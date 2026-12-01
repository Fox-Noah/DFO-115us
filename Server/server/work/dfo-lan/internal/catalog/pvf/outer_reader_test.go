package pvf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestOuterRuntimeReaderSyntheticSegmentBoundaries(t *testing.T) {
	client := writeSyntheticClient(t, t.TempDir())
	f, err := os.Open(filepath.Join(client.dir, "Script.pvf"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, outer, err := runtimeArchiveReader(f, int64(len(client.inner)), Options{Path: f.Name(), ClientDir: client.dir})
	if err != nil || !outer {
		t.Fatal(outer, err)
	}
	for _, span := range [][2]int{
		{0, headerSize}, {15, 123}, {outerPrefixSize - 9, 31},
		{outerBlockSize - 7, outerPrefixSize + 31}, {outerBlockSize + 3, 73},
		{len(client.inner) - 7, 19},
	} {
		got := make([]byte, span[1])
		n, err := r.ReadAt(got, int64(span[0]))
		end := min(len(client.inner), span[0]+span[1])
		if n != end-span[0] || !bytes.Equal(got[:n], client.inner[span[0]:end]) {
			t.Fatalf("span %v read %d differs", span, n)
		}
		if end-span[0] < span[1] && err != io.EOF {
			t.Fatal(err)
		}
	}
	got, err := io.ReadAll(io.NewSectionReader(r, 0, int64(len(client.inner))))
	if err != nil || !bytes.Equal(got, client.inner) {
		t.Fatal("stream parity", err)
	}
}

// Padding belongs to the compressed body; zlib's trailing bytes are unused.
// Keep the native header/group byte counts exact so the real parser is exercised.
func paddedCompactFixture(t *testing.T) []byte {
	raw := compactFixture(t)
	header := append([]byte(nil), raw[:headerSize]...)
	decryptProtected("iNfO", header)
	h := parseHeaderSizes(header)
	groupOff := headerSize + h.fileCount*fileItemSize + h.hashSize + h.nameSize
	bodyOff := groupOff + h.groupCount*groupItemSize
	body := append([]byte(nil), raw[bodyOff:]...)
	decryptProtected("mAIn", body)
	body = append(body, make([]byte, outerPrefixSize+123-len(raw))...)
	decryptProtected("mAIn", body)
	groups := append([]byte(nil), raw[groupOff:bodyOff]...)
	decryptProtected("Gidx", groups)
	binary.LittleEndian.PutUint32(groups, uint32(len(body)))
	decryptProtected("Gidx", groups)
	binary.LittleEndian.PutUint32(header[32:], uint32(len(body)))
	decryptProtected("iNfO", header)
	out := append(header, raw[headerSize:groupOff]...)
	out = append(out, groups...)
	return append(out, body...)
}

func TestOuterRuntimeArchiveSyntheticNativeParityAndNoCopy(t *testing.T) {
	client := writeSyntheticClient(t, t.TempDir())
	inner := paddedCompactFixture(t)
	path := filepath.Join(client.dir, "Script.pvf")
	writeFile(t, path, wrapOuter(t, inner, client.keys))
	t.Setenv("DFO_CLIENT_DIR", client.dir)
	cache := t.TempDir()
	for pass := 0; pass < 2; pass++ {
		// Normal current-client startup derives its cache identity without a pin.
		a, err := OpenReadOnlyCached(Options{Path: path}, "", cache, "synthetic-parser")
		if err != nil {
			t.Fatal(err)
		}
		if a.data != nil || a.backing == nil {
			t.Fatal("retained a complete memory archive")
		}
		if a.Snapshot().Checksum != hashBytes(inner) {
			t.Fatal("wrong inner cache identity")
		}
		if pass == 1 && a.MetadataCacheStats().Hits != 1 {
			t.Fatal("metadata cache not reused")
		}
		got, err := a.ReadText("dir/second.txt")
		if err != nil || got != "OK" {
			t.Fatal(got, err)
		}
		view, err := a.ReadOnlyView([]string{"dir/entry.stk"})
		if err != nil {
			t.Fatal(err)
		}
		a.Close()
		if _, err := view.Tokens("dir/entry.stk"); err != nil {
			t.Fatal(err)
		}
		view.Close()
	}
	pinned, err := OpenReadOnly(Options{Path: path}, hashBytes(inner))
	if err != nil {
		t.Fatal("explicit audit pin lost inner-byte identity", err)
	}
	pinned.Close()
	if _, err := OpenReadOnly(Options{Path: path}, "obsolete"); err == nil {
		t.Fatal("explicit audit source pin was ignored")
	}
	files, err := os.ReadDir(client.dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatal("unexpected archive copy", fmt.Sprint(files))
	}
}
