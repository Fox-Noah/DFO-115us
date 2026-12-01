// Package gmicons reads presentation assets from the current local client.
// Its stdio-only mode has no database, network listener or save writer.
package gmicons

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"

	"dfolan/internal/catalog/pvf"
)

func iconField(cells []pvf.Token) (string, int, bool) {
	for i, t := range cells {
		if t.Type != 3 || t.Text != "[icon]" {
			continue
		}
		sprite := ""
		for _, v := range cells[i+1:] {
			if v.Type == 3 {
				break
			}
			if v.Text != "" {
				sprite = v.Text
			}
			if v.Type == 0 && sprite != "" && v.Value >= 0 && v.Value < 1<<20 {
				return sprite, int(v.Value), true
			}
		}
		return "", 0, false
	}
	return "", 0, false
}

func Run(archive, packs string, input io.Reader, output io.Writer) error {
	r, err := Open(archive, packs)
	if err != nil {
		return err
	}
	defer r.Close()
	enc := json.NewEncoder(output)
	if err = enc.Encode(map[string]any{"ready": true, "source": r.Source()}); err != nil {
		return err
	}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 1024), 4096)
	for scanner.Scan() {
		var req struct {
			ID uint32 `json:"id"`
		}
		response := map[string]any{}
		err = json.Unmarshal(scanner.Bytes(), &req)
		if err == nil {
			response["id"] = req.ID
			icon := r.Icon(req.ID)
			if icon.Error != "" {
				err = errors.New(icon.Error)
				response["error"] = icon.Error
			} else {
				response["png"] = icon.PNG
				response["sprite"] = icon.Sprite
				response["frame"] = icon.Frame
			}
			if icon.Rarity >= 0 {
				response["rarity"] = icon.Rarity
			}
		}
		if err != nil {
			if _, exists := response["error"]; !exists {
				response["error"] = err.Error()
			}
		}
		if err = enc.Encode(response); err != nil {
			return err
		}
		r.a.ReleaseReadCaches()
	}
	return scanner.Err()
}
