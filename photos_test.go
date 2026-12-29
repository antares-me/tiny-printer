package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestOrientation(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	copy(src.Pix, []byte{1, 2, 3, 4, 5, 6})
	for k, expected := range []string{"123456", "415263", "654321", "362514", "321654", "142536", "456123", "635241"} {
		edit := photoEdit{turns: k % 4, mirror: k >= 4}
		w, h := edit.dimensions(src.Bounds())
		dst := image.NewGray(image.Rect(0, 0, w, h))
		edit.paint(dst, src, src.Bounds())
		for i, v := range dst.Pix {
			if v != expected[i]-'0' {
				t.Errorf("%d: %v, want %s", k, dst.Pix, expected)
				break
			}
		}
	}
}

func TestCropAfterTransform(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			src.SetGray(x, y, color.Gray{255})
		}
	}
	for _, tc := range []photoEdit{
		{0, false, [4]float64{0, 0, .5, 1}},
		{1, false, [4]float64{0, 0, 1, .5}},
		{2, false, [4]float64{.5, 0, 1, 1}},
		{3, false, [4]float64{0, .5, 1, 1}},
		{0, true, [4]float64{.5, 0, 1, 1}},
		{1, true, [4]float64{0, 0, 1, .5}},
	} {
		got, err := tc.printImage(src)
		if err != nil {
			t.Fatal(err)
		}
		if got.Bounds() != image.Rect(0, 0, width, width) {
			t.Fatal(got.Bounds())
		}
		for _, c := range got.Pix {
			if c != 255 {
				t.Fatalf("wrong crop: %+v", tc)
			}
		}
	}
}

func TestPhotoLimits(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 100, 100))
	for _, area := range [][4]float64{{0, 0, 0, 0}, {0, 0, 1, 2}, {0, 0, .01, 1}} {
		if _, err := (photoEdit{area: area}).printImage(src); err == nil {
			t.Fatal(area)
		}
	}
}

func TestPhotoWorker(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "два слова.jpg")
	thumb, strip := filepath.Join(dir, "view.png"), filepath.Join(dir, "print.png")
	src := image.NewRGBA(image.Rect(0, 0, 120, 60))
	for y := 0; y < 60; y++ {
		for x := 0; x < 120; x++ {
			c := color.RGBA{R: 255, A: 255}
			if x >= 60 {
				c = color.RGBA{255, 255, 255, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	if err = jpeg.Encode(f, src, nil); err != nil {
		t.Fatal(err)
	}
	f.Close()
	before, _ := os.ReadFile(input)
	if err = photoWorker([]string{input, thumb, strip, "1", "1", "0", "0.5", "1", "1", "300", "240"}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(input)
	if !bytes.Equal(before, after) {
		t.Fatal("modified original")
	}
	view, err := readPhoto(thumb)
	if err != nil {
		t.Fatal(err)
	}
	if view.Bounds() != image.Rect(0, 0, 120, 240) {
		t.Fatal(view.Bounds())
	}
	r, g, _, _ := view.At(60, 40).RGBA()
	if r <= g {
		t.Fatal("missing colour")
	}
	out, err := readPhoto(strip)
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds() != image.Rect(0, 0, width, width) {
		t.Fatal(out.Bounds())
	}
	if color.GrayModel.Convert(out.At(192, 192)).(color.Gray).Y != 255 {
		t.Fatal("wrong half")
	}
}
