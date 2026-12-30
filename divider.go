package main

import (
	"embed"
	"fmt"
	"image"
	"image/png"
	"os"
	"regexp"
	"strconv"

	"golang.org/x/image/draw"
)

//go:embed dividers/*.png
var dividerFiles embed.FS

var ornaments = map[string]string{
	"Звёзды": "stars", "Листья": "leaves", "Сердца": "hearts",
	"Шестерня": "gear", "Ромбы": "diamonds", "Лапки": "paws",
}

type divider struct {
	height         int
	ornament, path string
}

var dividerLine = regexp.MustCompile(`^\[\[([^ ]+) ([0-9]+) мм( (.+))?\]\]$`)

func parseDivider(s string) (*divider, error) {
	m := dividerLine.FindStringSubmatch(s)
	if m == nil {
		return nil, nil
	}
	name, path := m[1], m[4]
	ornament, ok := ornaments[name]
	if !ok && name != "Отступ" && name != "Фото" {
		return nil, nil
	}
	if (name == "Фото") != (path != "") {
		return nil, fmt.Errorf("укажите путь к изображению только для разделителя «Фото»")
	}
	mm, err := strconv.Atoi(m[2])
	if err != nil || mm < 1 || mm > 100 {
		return nil, fmt.Errorf("высота разделителя от 1 до 100 мм")
	}
	return &divider{height: mm * 8, ornament: ornament, path: path}, nil
}

func (d *divider) paint(dst *image.Gray, area image.Rectangle) error {
	var src image.Image
	var err error
	if d.path != "" {
		info, e := os.Stat(d.path)
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("нужен файл изображения")
		}
		src, err = readPhoto(d.path)
	} else if d.ornament != "" {
		f, e := dividerFiles.Open("dividers/" + d.ornament + ".png")
		if e != nil {
			return e
		}
		defer f.Close()
		src, err = png.Decode(f)
	} else {
		return nil
	}
	if err != nil {
		return err
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	scale := min(float64(area.Dx())/float64(w), float64(area.Dy())/float64(h))
	out := image.NewGray(image.Rect(0, 0, max(1, int(float64(w)*scale+0.5)), max(1, int(float64(h)*scale+0.5))))
	draw.Draw(out, out.Rect, image.White, image.Point{}, draw.Src)
	draw.BiLinear.Scale(out, out.Rect, src, src.Bounds(), draw.Over, nil)
	if d.path != "" {
		monochrome(out, true)
	}
	origin := area.Min.Add(area.Size().Sub(out.Rect.Size()).Div(2))
	draw.Draw(dst, out.Rect.Add(origin), out, image.Point{}, draw.Src)
	return nil
}
