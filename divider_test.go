package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDividerLayout(t *testing.T) {
	for _, along := range []bool{false, true} {
		render := func(marker string) []byte {
			t.Helper()
			p, err := renderStyled("Первый пункт\n"+marker+"Второй пункт", 36, "none", true, typography{along: along, align: "right"})
			if err != nil {
				t.Fatal(err)
			}
			monochrome(p, false)
			return p.Pix
		}
		plain := render("")
		gap := render("[[Отступ 5 мм]]\n")
		if !along && len(gap)-len(plain) != 40*width {
			t.Fatal("wrong gap height")
		}
		if bytes.Count(gap, []byte{0}) != bytes.Count(plain, []byte{0}) || bytes.Equal(plain, gap) {
			t.Fatal("gap added ink or did not move text")
		}
		for name := range ornaments {
			art := render("[[" + name + " 5 мм]]\n")
			if len(art) != len(gap) || bytes.Count(art, []byte{0}) <= bytes.Count(gap, []byte{0}) {
				t.Fatal(name, along)
			}
		}
	}
}

func TestDividerImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Моя картинка.png")
	data, err := dividerFiles.ReadFile("dividers/hearts.png")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	p, err := renderNote("[[Фото 5 мм "+path+"]]", 24, "none", false)
	if err != nil {
		t.Fatal(err)
	}
	want, err := renderNote("[[Сердца 5 мм]]", 24, "none", false)
	if err != nil || !bytes.Equal(p.Pix, want.Pix) {
		t.Fatal("custom image mismatch", err)
	}
	for _, marker := range []string{"[[Отступ 0 мм]]", "[[Фото 5 мм]]", "[[Фото 5 мм " + path + ".missing]]", "[[Лапки 101 мм]]"} {
		if _, err := renderNote(marker, 24, "none", false); err == nil {
			t.Fatal(marker)
		}
	}
}
