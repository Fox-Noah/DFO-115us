package main

import (
	"dnf.tools/npk/npkutil/imgfile"
	"encoding/json"
	"flag"
	"fmt"
	"image/color"
	"image/png"
	"os"
)

// Append new PNG frames through the common IMG writer; existing frame records,
// links, placement and compressed V2 payloads retain their original identities.
func cmdAppendFrames(args []string) error {
	fs := flag.NewFlagSet("append-frames", flag.ContinueOnError)
	mapping := fs.String("map", "", "JSON [{png:absolute-path,base_x:0,base_y:0}]")
	out := fs.String("out", "", "new IMG output")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 || *mapping == "" || *out == "" {
		return fmt.Errorf("append-frames <base.npk> <base.img> -map frames.json -out new.img")
	}
	n, err := openNPK(fs.Arg(0))
	if err != nil {
		return err
	}
	m, _, err := openIMG(n, fs.Arg(1))
	if err != nil {
		return err
	}
	frames, err := m.ExportFrames()
	if err != nil {
		return err
	}
	if m.SkippedFrames != 0 || m.PixelShort != 0 {
		return fmt.Errorf("source contains undecodable frame pixels")
	}
	original := len(frames)
	var rows []struct {
		PNG   string `json:"png"`
		BaseX int32  `json:"base_x"`
		BaseY int32  `json:"base_y"`
	}
	raw, err := os.ReadFile(*mapping)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("empty append map")
	}
	for _, row := range rows {
		f, err := os.Open(row.PNG)
		if err != nil {
			return err
		}
		im, err := png.Decode(f)
		f.Close()
		if err != nil {
			return err
		}
		b := im.Bounds()
		w, h := b.Dx(), b.Dy()
		pixels := make([]byte, w*h*4)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c := color.NRGBAModel.Convert(im.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				at := (y*w + x) * 4
				pixels[at], pixels[at+1], pixels[at+2], pixels[at+3] = c.R, c.G, c.B, c.A
			}
		}
		frames = append(frames, imgfile.Frame{Kind: imgfile.KindDirect, W: w, H: h, RGBA: pixels, BaseX: row.BaseX, BaseY: row.BaseY, FrameW: int32(w), FrameH: int32(h)})
	}
	data, err := imgfile.BuildV2IMG(frames)
	if err != nil {
		return err
	}
	if err = os.WriteFile(*out, data, 0644); err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"output": *out, "base_frames": original, "appended": len(rows), "output_frames": len(frames)})
}
