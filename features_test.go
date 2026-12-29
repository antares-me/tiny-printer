package main

import (
	"bytes"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPrinterSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := saveDevice("aa:bb:cc:dd:ee:ff"); err != nil {
		t.Fatal(err)
	}
	if err := saveDevice("bad"); err == nil {
		t.Fatal("invalid address")
	}
	addr, err := loadDevice()
	if err != nil || addr != "AA:BB:CC:DD:EE:FF" {
		t.Fatal(addr, err)
	}
	info, err := os.Stat(filepath.Join(dir, "tp", "config.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
}
func TestCharge(t *testing.T) {
	if n, ok := battery([]byte{0, 0, 0, 0x5e, 0x17, 0, 0, 0, 3, 1}); !ok || n != 94 {
		t.Fatal(n, ok)
	}
	for _, s := range [][]byte{nil, {0, 0, 0, 255, 0, 0, 0}} {
		if _, ok := battery(s); ok {
			t.Fatal(s)
		}
	}
}
func TestSymbols(t *testing.T) {
	if _, err := exec.LookPath("zint"); err != nil {
		t.Skip("requires zint")
	}
	for _, qr := range []bool{true, false} {
		value := "123456789012"
		if qr {
			value = "Привет, мир!"
		}
		p, err := renderCode(value, qr)
		if err != nil {
			t.Fatal(err)
		}
		black := bytes.Count(p.Pix, []byte{0})
		if p.Rect.Dx() != 384 || black == 0 || black+bytes.Count(p.Pix, []byte{255}) != len(p.Pix) {
			t.Fatal("bad raster")
		}
		for y := 0; y < p.Rect.Dy(); y++ {
			if p.GrayAt(0, y).Y != 255 || p.GrayAt(383, y).Y != 255 {
				t.Fatal("no quiet zone")
			}
		}
		path := filepath.Join(t.TempDir(), "preview.png")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, p); err != nil {
			t.Fatal(err)
		}
		f.Close()
		again, err := renderImage(path)
		if err != nil {
			t.Fatal(err)
		}
		monochrome(again, true)
		if !bytes.Equal(p.Pix, again.Pix) {
			t.Fatal("GUI print differs from preview")
		}
	}
	if _, err := renderCode("Кириллица", false); err == nil {
		t.Fatal("invalid Code 128")
	}
}
