package gmicons

import (
	"encoding/base64"
	"sync"

	"dfolan/internal/catalog"
	"dfolan/internal/catalog/pvf"
	"dfolan/internal/toolcmd/gmicons/npkicon"
)

// Icon is one item's presentation data read from the current local client.
// Rarity follows the client's [rarity] value; -1 means unknown.
type Icon struct {
	PNG    string `json:"png,omitempty"`
	Sprite string `json:"sprite,omitempty"`
	Frame  int    `json:"frame,omitempty"`
	Rarity int    `json:"rarity"`
	Error  string `json:"error,omitempty"`
}

// Reader is the in-process counterpart of the standalone -desktop-icons stdio
// renderer. It keeps the PVF index and the ImagePacks2 cache alive across
// requests, so a desktop GM can show real client item art per grid tile.
type Reader struct {
	mu    sync.Mutex
	a     *pvf.Archive
	index catalog.ItemIndex
	cache *npkicon.Cache
}

// Open prepares a read-only icon reader. It never touches player storage.
func Open(archive, packs string) (*Reader, error) {
	a, err := pvf.OpenReadOnly(pvf.Options{Path: archive, MaxBytes: 1 << 30}, "")
	if err != nil {
		return nil, err
	}
	index, err := catalog.ImportItemIndex(a)
	if err != nil {
		a.Close()
		return nil, err
	}
	return &Reader{a: a, index: index, cache: npkicon.NewCache(packs)}, nil
}

// Close releases the read-only archive.
func (r *Reader) Close() {
	if r != nil && r.a != nil {
		r.a.Close()
	}
}

// Source returns the checksum of the client archive backing this reader.
func (r *Reader) Source() string {
	if r == nil || r.a == nil {
		return ""
	}
	return r.a.Snapshot().Checksum
}

// Icon resolves the client's typed [icon] sprite and renders its PNG frame.
func (r *Reader) Icon(id uint32) Icon {
	out := Icon{Rarity: -1}
	if r == nil || r.a == nil {
		out.Error = "图标目录未就绪"
		return out
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.index.Items[id]
	if !ok {
		out.Error = "item absent in current client"
		return out
	}
	script, err := catalog.ResolveScript(r.a, entry.Path)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	sprite, frame, ok := iconField(script.Cells)
	if !ok {
		out.Error = "item has no source icon"
		return out
	}
	png, err := r.cache.PNG(sprite, frame)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	out.PNG = base64.StdEncoding.EncodeToString(png)
	out.Sprite = sprite
	out.Frame = frame
	for i, t := range script.Cells {
		if t.Type == 3 && t.Text == "[rarity]" && i+1 < len(script.Cells) && script.Cells[i+1].Type == 0 {
			out.Rarity = int(script.Cells[i+1].Value)
			break
		}
	}
	return out
}
