package main

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"testing"
)

func TestFrames(t *testing.T) {
	for name, b := range borders {
		t.Run(name, func(t *testing.T) {
			small, err := renderNote("Чай", 24, name, false)
			if err != nil {
				t.Fatal(err)
			}
			note, err := renderNote(strings.Repeat("Купить молоко и свежий хлеб ", 5)+"\n\nЗабрать заказ", 24, name, true)
			if err != nil {
				t.Fatal(err)
			}
			if note.Rect.Dx() != 384 || note.Rect.Dy() <= small.Rect.Dy() {
				t.Fatal("height unchanged")
			}
			boxes := 0
			prev := false
			for y := b.top; y < note.Rect.Dy()-b.bottom; y++ {
				ink := note.GrayAt(b.side, y).Y == 0
				if ink && !prev {
					boxes++
				}
				prev = ink
			}
			if boxes != 2 {
				t.Fatalf("expected two boxes, got %d", boxes)
			}
			if _, err = renderNote("Длинноесловобезпробелов", 96, name, true); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := renderNote("Чай", 24, "wrong", true); err == nil {
		t.Fatal("invalid style")
	}
}

func TestFrameRepeat(t *testing.T) {
	for name, b := range borders {
		if name == "none" {
			continue
		}
		f, err := frameFiles.Open("frames/" + name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		src, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		p, err := framedPage(name, src.Bounds().Dy()-b.top-b.bottom)
		if err != nil {
			t.Fatal(err)
		}
		original := image.NewGray(src.Bounds())
		draw.Draw(original, original.Bounds(), src, image.Point{}, draw.Src)
		if !bytes.Equal(original.Pix, p.Pix) {
			t.Errorf("%s: inconsistent repeat", name)
		}
	}
}
