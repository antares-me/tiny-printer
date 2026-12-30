package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTextSpans(t *testing.T) {
	path := filepath.Join(t.TempDir(), "styles")
	if err := os.WriteFile(path, []byte("bold 0 3\nitalic 2 4\nunderline 2 3\nstrike 4 5\nright 0 5\n"), 0600); err != nil {
		t.Fatal(err)
	}
	opts := typography{spans: path}
	got, err := opts.styles(5)
	want := []byte{bold | right, bold | right, bold | italic | underline | right, italic | right, strike | right}
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("styles %v, %v", got, err)
	}
	if _, err = renderStyled("Привет", 28, "none", false, opts); err != nil {
		t.Fatal(err)
	}
	if _, err = opts.styles(2); err == nil {
		t.Fatal("range beyond text accepted")
	}
}

func TestAlongTape(t *testing.T) {
	opts := typography{family: "Go Mono", heavy: true, slanted: true, along: true}
	p, err := renderStyled("Длинная надпись на ленте", 36, "cat", true, opts)
	if err != nil {
		t.Fatal(err)
	}
	if p.Rect.Dx() != 384 || p.Rect.Dy() <= 384 {
		t.Fatal(p.Bounds())
	}
	if _, err = renderStyled(strings.Repeat("Строка\n", 20), 36, "none", false, opts); err == nil {
		t.Fatal("excess lines would be clipped")
	}
}

func TestAlongTapeAlignment(t *testing.T) {
	for _, tc := range []struct {
		align     string
		low, high int
	}{{"left", 8, 88}, {"center", 152, 232}, {"right", 296, 376}} {
		t.Run(tc.align, func(t *testing.T) {
			// The GUI supplies paragraph tags, while the CLI uses -align.
			for _, gui := range []bool{false, true} {
				opt := typography{along: true, align: tc.align}
				if gui {
					opt.align = "left"
					if tc.align != "left" {
						opt.spans = filepath.Join(t.TempDir(), "styles")
						if err := os.WriteFile(opt.spans, []byte(tc.align+" 1 7\n"), 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				p, err := renderStyled("\nПривет", 28, "none", false, opt)
				if err != nil {
					t.Fatal(err)
				}
				count := 0
				for i, c := range p.Pix {
					if c < 128 {
						count++
						if x := i % width; x < tc.low || x >= tc.high {
							t.Fatalf("gui=%v: ink at x=%d", gui, x)
						}
					}
				}
				if count == 0 {
					t.Fatal("empty text")
				}
			}
		})
	}
}
