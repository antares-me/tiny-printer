package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"

	"io"
	"os"
	"os/signal"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const width = 384
const maxHeight = 12000

func page(h int) (*image.Gray, error) {
	if h < 1 || h > maxHeight {
		return nil, fmt.Errorf("высота %d вне диапазона 1–%d строк", h, maxHeight)
	}
	p := image.NewGray(image.Rect(0, 0, width, max(90, h)))
	for i := range p.Pix {
		p.Pix[i] = 255
	}
	return p, nil
}

func renderText(s string, size int) (*image.Gray, error) {
	return renderNote(s, size, "none", false)
}

func renderNote(s string, size int, style string, checklist bool) (*image.Gray, error) {
	b, ok := borders[style]
	if !ok {
		return nil, fmt.Errorf("неизвестная рамка %q", style)
	}

	if !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
		return nil, fmt.Errorf("нужен непустой текст UTF-8")
	}
	if size < 8 || size > 96 {
		return nil, fmt.Errorf("размер шрифта от 8 до 96")
	}
	f, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	m := face.Metrics()
	step := m.Height.Ceil() + 3
	box := min(36, max(8, size*2/3))
	left := b.side
	if checklist {
		left += box + max(6, box/2)
	}
	available := width - left - b.side
	var lines []string
	starts := make(map[int]bool)
	for _, para := range strings.Split(strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n") {
		if checklist && strings.TrimSpace(para) != "" {
			starts[len(lines)] = true
		}
		var line string
		for _, word := range strings.Fields(para) {
			if line != "" {
				if font.MeasureString(face, line+" "+word).Ceil() <= available {
					line += " " + word
					continue
				}
				lines = append(lines, line)
				line = ""
			}
			for _, r := range word {
				if _, ok := face.GlyphAdvance(r); !ok {
					return nil, fmt.Errorf("в шрифте нет символа %q", r)
				}
				if font.MeasureString(face, line+string(r)).Ceil() > available {
					lines = append(lines, line)
					line = ""
				}
				line += string(r)
				if len(lines)*step > maxHeight {
					return nil, fmt.Errorf("слишком длинный текст")
				}
			}
		}
		lines = append(lines, line)
	}
	p, err := framedPage(style, len(lines)*step)
	if err != nil {
		return nil, err
	}
	d := font.Drawer{Dst: p, Src: image.Black, Face: face}
	for i, line := range lines {
		baseline := b.top + m.Ascent.Ceil() + i*step
		if starts[i] {
			drawBox(p, b.side, baseline-(size*7/10+box)/2, box)
		}
		d.Dot = fixed.P(left, baseline)
		d.DrawString(line)
	}
	return p, nil
}

func renderImage(path string) (*image.Gray, error) {
	src, err := readPhoto(path)
	if err != nil {
		return nil, err
	}
	e := photoEdit{area: [4]float64{0, 0, 1, 1}}
	p, err := e.printImage(src)
	if err != nil || p.Rect.Dy() >= 90 {
		return p, err
	}
	padded, err := page(90)
	if err != nil {
		return nil, err
	}
	copy(padded.Pix, p.Pix)
	return padded, nil
}

// Floyd–Steinberg distributes the quantization error to unprocessed pixels.
func monochrome(p *image.Gray, dither bool) {
	var row, next [width + 2]int
	for y := 0; y < p.Rect.Dy(); y++ {
		for x := 1; x <= width; x++ {
			v := int(p.GrayAt(x-1, y).Y) + row[x]/16
			ink := 0
			if v >= 128 {
				ink = 255
			}
			p.SetGray(x-1, y, color.Gray{Y: byte(ink)})
			if dither {
				e := v - ink
				row[x+1] += 7 * e
				next[x-1] += 3 * e
				next[x] += 5 * e
				next[x+1] += e
			}
		}
		row, next = next, [width + 2]int{}
	}
}

func run() error {
	if len(os.Args) > 1 && os.Args[1] == "_fit" {
		return fitThumbnail(os.Args[2:])
	}
	if len(os.Args) > 1 && os.Args[1] == "_photo" {
		return photoWorker(os.Args[2:])
	}
	direct := flag.Bool("direct", false, "прямое BLE-подключение к публичному MAC из -device")
	bluez := flag.Bool("bluez", false, "подключиться через BlueZ вместо прямого BLE")
	gui := flag.Bool("gui", false, "открыть окно печати")
	save := flag.String("save-device", "", "сохранить MAC принтера по умолчанию")
	qr := flag.String("qr", "", "QR-код UTF-8")
	barcode := flag.String("barcode", "", "штрихкод Code 128")
	debug := flag.Bool("debug", false, "показать этапы подключения BlueZ")
	timeout := flag.Duration("connect-timeout", 35*time.Second, "тайм-аут одной попытки подключения")
	scan := flag.Bool("scan", false, "найти BLE-устройства")
	status := flag.Bool("status", false, "проверить связь без печати")
	device := flag.String("device", "", "имя Bluetooth или MAC-адрес")
	style := flag.String("frame", "none", "рамка текста: none, clip, cat, leaf, night, post, pixel, purity")
	checklist := flag.Bool("checklist", false, "добавить квадратики к строкам списка")
	msg := flag.String("text", "", "текст или - для stdin")
	file := flag.String("image", "", "изображение PNG или JPEG")
	size := flag.Int("size", 28, "размер текста в пикселях")
	preview := flag.String("preview", "", "сохранить PNG без печати")
	density := flag.Int("density", 93, "плотность 1–255")
	delay := flag.Duration("delay", 12*time.Millisecond, "пауза между пакетами")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "tp [-gui | -scan | -status | -save-device MAC | -text текст | -image файл | -qr данные | -barcode данные] [параметры]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if len(os.Args) == 1 {
		*gui = true
	}
	n := 0
	for _, v := range []bool{*gui, *save != "", *qr != "", *barcode != "", *scan, *status, *msg != "", *file != ""} {
		if v {
			n++
		}
	}
	if n != 1 || flag.NArg() != 0 || ((*scan || *status || *gui || *save != "") && *preview != "") {
		flag.Usage()
		return fmt.Errorf("выберите один режим")
	}
	if (*style != "none" || *checklist) && *msg == "" {
		return fmt.Errorf("-frame и -checklist применяются к -text")
	}
	if *save != "" {
		return saveDevice(*save)
	}
	if *bluez && *direct {
		return fmt.Errorf("выберите один способ подключения")
	}
	if *device == "" && *preview == "" && !*scan {
		addr, e := loadDevice()
		if e != nil {
			return e
		}
		*device = addr
	}
	if *gui {
		return launchGUI(*device)
	}
	if *timeout <= 0 {
		return fmt.Errorf("тайм-аут должен быть положительным")
	}
	if *density < 1 || *density > 255 || *delay < 0 || *delay > time.Second {
		return fmt.Errorf("проверьте параметры устройства, плотности и задержки")
	}
	var p *image.Gray
	var err error
	if *qr != "" {
		p, err = renderCode(*qr, true)
	} else if *barcode != "" {
		p, err = renderCode(*barcode, false)
	} else if *file != "" {
		p, err = renderImage(*file)
	} else if *msg != "" {
		if *msg == "-" {
			b, e := io.ReadAll(io.LimitReader(os.Stdin, 65537))
			if e != nil {
				return e
			}
			*msg = string(b)
		}
		if len(*msg) > 65536 {
			return fmt.Errorf("текст длиннее 64 КиБ")
		}
		p, err = renderNote(*msg, *size, *style, *checklist)
	}
	if err != nil {
		return err
	}
	if p != nil {
		monochrome(p, *file != "")
		if *preview != "" {
			return savePNG(*preview, p)
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	_, macErr := macAddress(*device)
	if *direct || (!*scan && !*bluez && macErr == nil) {
		if *scan {
			return fmt.Errorf("-direct несовместим с -scan")
		}
		return directBLE(ctx, *device, p, byte(*density), *delay, *timeout, *debug)
	}
	return bluetooth(ctx, *scan, *device, p, byte(*density), *delay, *timeout, *debug)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}
