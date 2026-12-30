package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestColumns(t *testing.T) {
	for _, tc := range []struct {
		ratio  string
		specs  []string
		widths []int
	}{
		{"", []string{"qr:https://example.org", "text:Расписание занятий"}, []int{180, 180}},
		{"2:1", []string{"text:Мои заметки", "image:frames/cat.png"}, []int{240, 120}},
		{"1:2", []string{"image:frames/leaf.png", "text:Заголовок\n[[Листья 4 мм]]\nТекст"}, []int{120, 240}},
		{"1:1:1", []string{"qr:Привет", "text:Текст", "image:frames/cat.png"}, []int{117, 118, 117}},
	} {
		p, err := renderColumns(tc.specs, tc.ratio, 24, false, typography{})
		if err != nil {
			t.Fatal(err)
		}
		if p.Rect.Dx() != width {
			t.Fatal(p.Rect)
		}
		x := 8
		for _, w := range tc.widths {
			ink := false
			for y := 0; y < p.Rect.Dy(); y++ {
				row := p.Pix[y*p.Stride:][:width]
				if bytes.Count(row[x-8:x], []byte{255}) != 8 {
					t.Fatal("ink in gutter")
				}
				ink = ink || bytes.Contains(row[x:x+w], []byte{0})
			}
			if !ink {
				t.Fatalf("empty column at %d", x)
			}
			x += w + 8
		}
		if x != width {
			t.Fatal(x)
		}
	}
}

func TestColumnWrapping(t *testing.T) {
	text := "text:" + strings.Repeat("слово ", 10)
	narrow, err := renderColumns([]string{text, "text:Б"}, "1:2", 24, false, typography{})
	if err != nil {
		t.Fatal(err)
	}
	wide, err := renderColumns([]string{text, "text:Б"}, "2:1", 24, false, typography{})
	if err != nil || wide.Rect.Dy() >= narrow.Rect.Dy() {
		t.Fatal("expected fewer rows in wide column", err)
	}
}

func TestColumnErrors(t *testing.T) {
	for _, specs := range [][]string{{"text:А"}, {"text:А", "qr:"}, {"text:А", "unknown:x"}, {"text:A", "image:missing.png"}, {"text:A", "qr:" + strings.Repeat("a", 900)}} {
		if _, err := renderColumns(specs, "", 24, false, typography{}); err == nil {
			t.Fatal("invalid columns accepted")
		}
	}
	if _, err := renderColumns([]string{"text:A", "text:B"}, "1:1:1", 24, false, typography{}); err == nil {
		t.Fatal("invalid ratio accepted")
	}
}
