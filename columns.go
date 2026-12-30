package main

import (
	"fmt"
	"image"
	"image/draw"
	"strings"
)

func columnWidths(n int, ratio string) ([]int, error) {
	// Eight dots each for outer margins and gutters.
	switch {
	case n == 2 && (ratio == "" || ratio == "1:1"):
		return []int{180, 180}, nil
	case n == 2 && ratio == "1:2":
		return []int{120, 240}, nil
	case n == 2 && ratio == "2:1":
		return []int{240, 120}, nil
	case n == 3 && (ratio == "" || ratio == "1:1:1"):
		return []int{117, 118, 117}, nil
	default:
		return nil, fmt.Errorf("задайте две или три колонки и подходящее соотношение ширин")
	}
}

func renderColumn(spec string, w, size int, checklist bool, opt typography) (*image.Gray, error) {
	kind, value, ok := strings.Cut(spec, ":")
	if !ok {
		return nil, fmt.Errorf("укажите тип и значение, например text:Привет")
	}
	switch kind {
	case "text":
		if len(value) > 65536 {
			return nil, fmt.Errorf("текст длиннее 64 КиБ")
		}
		return textAtWidth(value, size, "none", checklist, opt, w)
	case "qr":
		if strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("введите текст или ссылку для QR-кода")
		}
		return codeAtWidth(value, true, w)
	case "image":
		if strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("выберите файл PNG или JPEG")
		}
		src, err := readPhoto(value)
		if err != nil {
			return nil, err
		}
		p, err := (photoEdit{area: [4]float64{0, 0, 1, 1}}).printAtWidth(src, w)
		if err != nil {
			return nil, err
		}
		monochrome(p, true)
		return p, nil
	default:
		return nil, fmt.Errorf("выберите text, qr или image")
	}
}

func renderColumns(specs []string, ratio string, size int, checklist bool, opt typography) (*image.Gray, error) {
	widths, err := columnWidths(len(specs), ratio)
	if err != nil {
		return nil, err
	}
	parts := make([]*image.Gray, len(specs))
	h := 0
	for i, spec := range specs {
		parts[i], err = renderColumn(spec, widths[i], size, checklist, opt)
		if err != nil {
			return nil, fmt.Errorf("колонка %d: %w", i+1, err)
		}
		h = max(h, parts[i].Rect.Dy())
	}
	p, err := page(h + 16)
	if err != nil {
		return nil, err
	}
	x := 8
	for _, part := range parts {
		y := (p.Rect.Dy() - part.Rect.Dy()) / 2
		draw.Draw(p, part.Rect.Add(image.Pt(x, y)), part, image.Point{}, draw.Src)
		x += part.Rect.Dx() + 8
	}
	return p, nil
}
