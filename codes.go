package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os/exec"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/draw"
)

func renderCode(value string, qr bool) (*image.Gray, error) {
	return codeAtWidth(value, qr, width)
}

func codeAtWidth(value string, qr bool, wanted int) (*image.Gray, error) {
	if strings.TrimSpace(value) == "" || !utf8.ValidString(value) || len(value) > 4096 {
		return nil, fmt.Errorf("проверьте содержимое кода")
	}
	args := []string{"--scale=0.5", "--quietzones", "--notext", "--direct", "--filetype=PNG", "-i", "-"}
	if qr {
		args = append(args, "-b", "QRCODE", "--eci=26", "--secure=2")
	} else {
		for _, c := range value {
			if c < 32 || c > 126 {
				return nil, fmt.Errorf("Code 128 поддерживает печатные символы ASCII, для кириллицы выберите QR")
			}
		}
		args = append(args, "-b", "CODE128", "--height=45")
	}
	cmd := exec.Command("zint", args...)
	cmd.Stdin = strings.NewReader(value)
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	raw, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("для QR-кодов и Code 128 установите Zint (команда zint)")
		}
		return nil, fmt.Errorf("Zint: %w %s", err, strings.TrimSpace(diagnostic.String()))
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	// At scale 0.5 each module is one pixel, including quiet zones.
	scale := wanted / src.Bounds().Dx()
	if scale < 2 {
		return nil, fmt.Errorf("код слишком широк для %d точек, сократите данные", wanted)
	}
	w := scale * src.Bounds().Dx()
	h := scale * src.Bounds().Dy()
	margin := 0
	if !qr {
		margin = 12
	}
	p := whiteCanvas(wanted, h+2*margin)
	left := (wanted - w) / 2
	draw.NearestNeighbor.Scale(p, image.Rect(left, margin, left+w, margin+h), src, src.Bounds(), draw.Src, nil)
	return p, nil
}
