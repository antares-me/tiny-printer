package main

import (
	"embed"
	"fmt"
	"image"
	"image/draw"
	"image/png"
)

//go:embed frames/*.png
var frameFiles embed.FS

// Insets reserve the illustrations. Only the straight side rails repeat.
type border struct{ side, top, bottom, period int }

var borders = map[string]border{
	"none":   {8, 8, 8, 1},
	"clip":   {37, 68, 76, 1},
	"cat":    {30, 92, 60, 1},
	"leaf":   {40, 108, 108, 1},
	"night":  {32, 74, 65, 1},
	"post":   {36, 65, 42, 24},
	"pixel":  {32, 68, 62, 1},
	"purity": {43, 225, 75, 1},
}

func framedPage(name string, body int) (*image.Gray, error) {
	b, ok := borders[name]
	if !ok {
		return nil, fmt.Errorf("неизвестная рамка %q", name)
	}
	height := body + b.top + b.bottom
	if name == "none" {
		return page(height)
	}
	f, err := frameFiles.Open("frames/" + name + ".png")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	art, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	// Match the phase of the diagonal stripes where the lower cap starts.
	height += ((art.Bounds().Dy()-height)%b.period + b.period) % b.period
	p, err := page(height)
	if err != nil {
		return nil, err
	}
	h := p.Rect.Dy()
	bottom := h - b.bottom
	for y := 0; y < h; y++ {
		source := y
		if y >= bottom {
			source = art.Bounds().Dy() - h + y
		} else if y >= b.top {
			source = b.top + (y-b.top)%b.period
		}
		draw.Draw(p, image.Rect(0, y, width, y+1), art, image.Pt(0, source), draw.Src)
	}
	return p, nil
}

func drawBox(p *image.Gray, x, y, side int) {
	r := image.Rect(x, y, x+side, y+side)
	draw.Draw(p, r, image.Black, image.Point{}, draw.Src)
	draw.Draw(p, r.Inset(max(1, side/8)), image.White, image.Point{}, draw.Src)
}
