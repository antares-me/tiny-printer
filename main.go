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
	"time"
)

const width = 384
const maxHeight = 12000

func page(h int) (*image.Gray, error) {
	if h < 1 || h > maxHeight {
		return nil, fmt.Errorf("высота %d вне диапазона 1–%d строк", h, maxHeight)
	}
	return whiteCanvas(width, max(90, h)), nil
}

func whiteCanvas(w, h int) *image.Gray {
	p := image.NewGray(image.Rect(0, 0, w, h))
	for i := range p.Pix {
		p.Pix[i] = 255
	}
	return p
}

func renderText(s string, size int) (*image.Gray, error) {
	return renderNote(s, size, "none", false)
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
	w := p.Rect.Dx()
	row, next := make([]int, w+2), make([]int, w+2)
	for y := 0; y < p.Rect.Dy(); y++ {
		for x := 1; x <= w; x++ {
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
		row, next = next, row
		clear(next)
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
	var opt typography
	flag.StringVar(&opt.family, "font", "Go", "шрифт Go, Go Mono или системное семейство")
	flag.StringVar(&opt.align, "align", "left", "выравнивание left, center, right")
	flag.BoolVar(&opt.heavy, "bold", false, "жирный текст")
	flag.BoolVar(&opt.slanted, "italic", false, "наклонный текст")
	flag.BoolVar(&opt.underlined, "underline", false, "подчёркнутый текст")
	flag.BoolVar(&opt.crossed, "strike", false, "зачёркнутый текст")
	flag.BoolVar(&opt.along, "along", false, "печатать текст вдоль ленты")
	flag.StringVar(&opt.spans, "styles", "", "файл диапазонов форматирования редактора")
	var columns []string
	flag.Func("column", "колонка text:текст, qr:данные или image:путь (2–3 раза)", func(v string) error { columns = append(columns, v); return nil })
	ratio := flag.String("ratio", "", "ширины колонок: 1:1, 1:2, 2:1 или 1:1:1")
	msg := flag.String("text", "", "текст или - для stdin")
	file := flag.String("image", "", "изображение PNG или JPEG")
	size := flag.Int("size", 28, "размер текста в пикселях")
	preview := flag.String("preview", "", "сохранить PNG без печати")
	density := flag.Int("density", 93, "плотность 1–255")
	delay := flag.Duration("delay", 12*time.Millisecond, "пауза между пакетами")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "tp [-gui | -scan | -status | -save-device MAC | -text текст | -image файл | -qr данные | -barcode данные | -column тип:значение -column тип:значение] [параметры]")
		flag.PrintDefaults()
	}
	flag.Parse()
	if len(os.Args) == 1 {
		*gui = true
	}
	n := 0
	for _, v := range []bool{*gui, *save != "", *qr != "", *barcode != "", *scan, *status, *msg != "", *file != "", len(columns) > 0} {
		if v {
			n++
		}
	}
	if n != 1 || flag.NArg() != 0 || ((*scan || *status || *gui || *save != "") && *preview != "") {
		flag.Usage()
		return fmt.Errorf("выберите один режим")
	}
	if *ratio != "" && len(columns) == 0 {
		return fmt.Errorf("-ratio требует -column")
	}
	if len(columns) > 0 && (*style != "none" || opt.along || opt.spans != "") {
		return fmt.Errorf("рамки, -along и -styles недоступны для колонок")
	}
	if (*style != "none" || *checklist || opt != (typography{family: "Go", align: "left"})) && *msg == "" && len(columns) == 0 {
		return fmt.Errorf("форматирование доступно для -text")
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
	if len(columns) > 0 {
		p, err = renderColumns(columns, *ratio, *size, *checklist, opt)
	} else if *qr != "" {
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
		p, err = renderStyled(*msg, *size, *style, *checklist, opt)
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
