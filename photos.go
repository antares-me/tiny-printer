package main

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"strconv"

	"golang.org/x/image/draw"
)

// Coordinates are fractions of the displayed (rotated, then mirrored) photo.
type photoEdit struct {
	turns  int
	mirror bool
	area   [4]float64
}

func (e photoEdit) sourceRect(bounds image.Rectangle) (image.Rectangle, error) {
	x, y, r, b := e.area[0], e.area[1], e.area[2], e.area[3]
	if !(0 <= x && x < r && r <= 1 && 0 <= y && y < b && b <= 1) || e.turns < 0 || e.turns > 3 {
		return image.Rectangle{}, fmt.Errorf("неверная область фото")
	}
	if e.mirror {
		x, r = 1-r, 1-x
	}
	for i := 0; i < e.turns; i++ {
		x, y, r, b = y, 1-r, b, 1-x
	}
	scale := func(f float64, n int) int { return int(math.Round(f * float64(n))) }
	left, top := min(bounds.Dx()-1, scale(x, bounds.Dx())), min(bounds.Dy()-1, scale(y, bounds.Dy()))
	return image.Rect(left, top, max(left+1, scale(r, bounds.Dx())), max(top+1, scale(b, bounds.Dy()))).Add(bounds.Min), nil
}

func (e photoEdit) dimensions(rect image.Rectangle) (int, int) {
	if e.turns%2 != 0 {
		return rect.Dy(), rect.Dx()
	}
	return rect.Dx(), rect.Dy()
}

// Scale the original crop before changing orientation so a large original
// never needs a second full-resolution buffer.
func (e photoEdit) paint(dst draw.Image, src image.Image, rect image.Rectangle) {
	w, h := e.dimensions(dst.Bounds())
	if e.turns == 0 && !e.mirror {
		draw.BiLinear.Scale(dst, dst.Bounds(), src, rect, draw.Over, nil)
		return
	}
	tmp := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(tmp, tmp.Bounds(), image.White, image.Point{}, draw.Src)
	draw.BiLinear.Scale(tmp, tmp.Bounds(), src, rect, draw.Over, nil)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u, v := x, y
			switch e.turns {
			case 1:
				u, v = h-1-y, x
			case 2:
				u, v = w-1-x, h-1-y
			case 3:
				u, v = y, w-1-x
			}
			if e.mirror {
				u = dst.Bounds().Dx() - 1 - u
			}
			dst.Set(u, v, tmp.RGBAAt(x, y))
		}
	}
}

func readPhoto(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c, format, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if c.Width <= 0 || c.Height <= 0 || c.Width > 24000000/c.Height {
		return nil, fmt.Errorf("допустимо до 24 мегапикселей")
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(f)
	if err == nil && format == "jpeg" {
		if _, err = f.Seek(0, 0); err != nil {
			return nil, err
		}
		if n := jpegOrientation(f); n != 1 {
			return orientedPhoto{src, n}, nil
		}
	}
	return src, err
}

func (e photoEdit) printImage(src image.Image) (*image.Gray, error) {
	return e.printAtWidth(src, width)
}

func (e photoEdit) printAtWidth(src image.Image, target int) (*image.Gray, error) {
	rect, err := e.sourceRect(src.Bounds())
	if err != nil {
		return nil, err
	}
	w, h := e.dimensions(rect)
	rows := max(1, int(math.Round(float64(h)*float64(target)/float64(w))))
	if rows > maxHeight {
		return nil, fmt.Errorf("слишком узкая область, увеличьте ширину выделения")
	}
	dst := whiteCanvas(target, rows)
	e.paint(dst, src, rect)
	return dst, nil
}

func (e photoEdit) thumbnail(src image.Image, maxW, maxH int) *image.RGBA {
	w, h := e.dimensions(src.Bounds())
	factor := min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	out := image.NewRGBA(image.Rect(0, 0, max(1, int(math.Round(float64(w)*factor))), max(1, int(math.Round(float64(h)*factor)))))
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
	e.paint(out, src, src.Bounds())
	return out
}

func savePNG(path string, p image.Image) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	err = png.Encode(f, p)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

// The Tk editor starts one worker at a time, keeping image decoding out of
// the event loop. Both PNGs are disposable files in the private GUI directory.
func photoWorker(args []string) error {
	if len(args) != 11 {
		return fmt.Errorf("неверные параметры редактора")
	}
	var e photoEdit
	var err error
	if e.turns, err = strconv.Atoi(args[3]); err != nil {
		return err
	}
	if e.mirror, err = strconv.ParseBool(args[4]); err != nil {
		return err
	}
	for i := range e.area {
		if e.area[i], err = strconv.ParseFloat(args[5+i], 64); err != nil {
			return err
		}
	}
	w, ew := strconv.Atoi(args[9])
	h, eh := strconv.Atoi(args[10])
	if ew != nil || eh != nil || w < 1 || h < 1 || w > 2048 || h > 2048 {
		return fmt.Errorf("неверный размер миниатюры")
	}
	src, err := readPhoto(args[0])
	if err != nil {
		return err
	}
	if err = savePNG(args[1], e.thumbnail(src, w, h)); err != nil {
		return err
	}
	strip, err := e.printImage(src)
	if err != nil {
		return err
	}
	monochrome(strip, true)
	return savePNG(args[2], strip)
}

// Fit a cached colour thumbnail to the editor without opening the original.
func fitThumbnail(args []string) error {
	if len(args) != 4 {
		return fmt.Errorf("неверные параметры миниатюры")
	}
	w, ew := strconv.Atoi(args[2])
	h, eh := strconv.Atoi(args[3])
	if ew != nil || eh != nil || w < 1 || h < 1 || w > 2048 || h > 2048 {
		return fmt.Errorf("неверный размер миниатюры")
	}
	src, err := readPhoto(args[0])
	if err != nil {
		return err
	}
	return savePNG(args[1], (photoEdit{}).thumbnail(src, w, h))
}
