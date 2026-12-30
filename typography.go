package main

import (
	"bufio"
	"fmt"
	"image"
	"image/draw"
	"os"
	"os/exec"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	bold = 1 << iota
	italic
	underline
	strike
	center
	right
)

type typography struct {
	family, align, spans                       string
	heavy, slanted, underlined, crossed, along bool
}

func (opt typography) styles(n int) ([]byte, error) {
	var base byte
	switch opt.align {
	case "", "left":
	case "center":
		base = center
	case "right":
		base = right
	default:
		return nil, fmt.Errorf("выравнивание: left, center или right")
	}
	if opt.heavy {
		base |= bold
	}
	if opt.slanted {
		base |= italic
	}
	if opt.underlined {
		base |= underline
	}
	if opt.crossed {
		base |= strike
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = base
	}
	if opt.spans == "" {
		return out, nil
	}
	f, err := os.Open(opt.spans)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	tags := map[string]byte{"bold": bold, "italic": italic, "underline": underline, "strike": strike, "center": center, "right": right}
	for scanner.Scan() {
		var tag string
		var start, end int
		if _, err := fmt.Sscan(scanner.Text(), &tag, &start, &end); err != nil || tags[tag] == 0 || start < 0 || start > end || end > n {
			return nil, fmt.Errorf("неверный диапазон форматирования")
		}
		for i := start; i < end; i++ {
			out[i] |= tags[tag]
		}
	}
	return out, scanner.Err()
}

func textFace(family string, variant byte, size int) (font.Face, error) {
	var data []byte
	switch family {
	case "", "Go":
		data = [4][]byte{goregular.TTF, gobold.TTF, goitalic.TTF, gobolditalic.TTF}[variant]
	case "Go Mono":
		data = [4][]byte{gomono.TTF, gomonobold.TTF, gomonoitalic.TTF, gomonobolditalic.TTF}[variant]
	default:
		pattern := family
		if variant&bold != 0 {
			pattern += ":weight=bold"
		}
		if variant&italic != 0 {
			pattern += ":slant=italic"
		}
		path, err := exec.Command("fc-match", "-f", "%{file}", "--", pattern).Output()
		if err != nil {
			return nil, fmt.Errorf("поиск шрифта %q: %w", family, err)
		}
		data, err = os.ReadFile(string(path))
		if err != nil {
			return nil, err
		}
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("шрифт %q: %w", family, err)
	}
	return opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 72})
}

type glyph struct {
	char    rune
	style   byte
	advance fixed.Int26_6
}
type printLine struct {
	chars   []glyph
	length  fixed.Int26_6
	align   byte
	box     bool
	divider *divider
}

// Break at spaces when possible, and split an oversized word by glyph.
func wrapParagraph(chars []glyph, limit int, align byte, checklist bool) []printLine {
	if len(chars) == 0 {
		return []printLine{{}}
	}
	var lines []printLine
	for len(chars) > 0 {
		var length, breakWidth fixed.Int26_6
		end, lastSpace := 0, -1
		for end < len(chars) {
			g := chars[end]
			if g.char == ' ' {
				lastSpace, breakWidth = end, length
			}
			if end > 0 && (length+g.advance).Ceil() > limit {
				break
			}
			length += g.advance
			end++
		}
		if end < len(chars) && lastSpace > 0 {
			end, length = lastSpace, breakWidth
		}
		lines = append(lines, printLine{chars: chars[:end], length: length, align: align, box: checklist && len(lines) == 0})
		chars = chars[end:]
		if len(chars) > 0 && chars[0].char == ' ' {
			chars = chars[1:]
		}
	}
	return lines
}

func renderNote(s string, size int, style string, checklist bool) (*image.Gray, error) {
	return renderStyled(s, size, style, checklist, typography{})
}

func alignmentOffset(align byte, space int) int {
	switch align {
	case center:
		return space / 2
	case right:
		return space
	default:
		return 0
	}
}

func renderStyled(s string, size int, style string, checklist bool, opt typography) (*image.Gray, error) {
	return textAtWidth(s, size, style, checklist, opt, width)
}

func textAtWidth(s string, size int, style string, checklist bool, opt typography, target int) (*image.Gray, error) {
	b, ok := borders[style]
	if target != width {
		b = border{period: 1}
	}
	if !ok {
		return nil, fmt.Errorf("неизвестная рамка %q", style)
	}
	if !utf8.ValidString(s) || strings.TrimSpace(s) == "" {
		return nil, fmt.Errorf("нужен непустой текст UTF-8")
	}
	if size < 8 || size > 96 {
		return nil, fmt.Errorf("размер шрифта от 8 до 96")
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	styles, err := opt.styles(utf8.RuneCountInString(s))
	if err != nil {
		return nil, err
	}
	var faces [4]font.Face
	defer func() {
		for _, f := range faces {
			if f != nil {
				f.Close()
			}
		}
	}()
	ascent, descent := 0, 0
	for _, mask := range styles {
		v := mask & (bold | italic)
		if faces[v] != nil {
			continue
		}
		f, err := textFace(opt.family, v, size)
		if err != nil {
			return nil, err
		}
		faces[v] = f
		m := f.Metrics()
		ascent = max(ascent, m.Ascent.Ceil())
		descent = max(descent, m.Descent.Ceil(), m.Height.Ceil()-m.Ascent.Ceil())
	}
	step := ascent + descent + 3
	box := min(36, max(8, size*2/3))
	indent := 0
	if checklist {
		indent = box + max(6, box/2)
	}
	// Keep slanted glyphs clear of the frame and the ends of the strip.
	padding := 0
	if faces[italic] != nil || faces[bold|italic] != nil {
		padding = max(2, size/5)
	}
	available := target - 2*b.side
	if opt.along {
		available = maxHeight - b.top - b.bottom - b.period + 1
	}
	var lines []printLine
	pos := 0
	for _, para := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
		div, err := parseDivider(para)
		if err != nil {
			return nil, err
		}
		if div != nil {
			lines = append(lines, printLine{divider: div})
			pos += utf8.RuneCountInString(para) + 1
			continue
		}
		var chars []glyph
		var align, spaceStyle byte
		space := false
		for _, r := range para {
			mask := styles[pos]
			pos++
			if unicode.IsSpace(r) {
				space = len(chars) > 0
				spaceStyle = mask
				continue
			}
			if len(chars) == 0 {
				align = mask & (center | right)
			}
			if space {
				adv, _ := faces[spaceStyle&(bold|italic)].GlyphAdvance(' ')
				chars = append(chars, glyph{' ', spaceStyle, adv})
				space = false
			}
			adv, found := faces[mask&(bold|italic)].GlyphAdvance(r)
			if !found {
				return nil, fmt.Errorf("в шрифте нет символа %q", r)
			}
			if adv.Ceil() > available-indent-2*padding {
				return nil, fmt.Errorf("символ %q не помещается, уменьшите шрифт", r)
			}
			chars = append(chars, glyph{r, mask, adv})
		}
		pos++
		lines = append(lines, wrapParagraph(chars, available-indent-2*padding, align, checklist)...)
	}
	textHeight := 0
	for _, line := range lines {
		if line.divider != nil {
			textHeight += line.divider.height
		} else {
			textHeight += step
		}
	}
	body := textHeight
	if opt.along {
		if body > width-2*b.side {
			return nil, fmt.Errorf("слишком много строк вдоль ленты, уменьшите шрифт или число строк")
		}
		body = 0
		for _, line := range lines {
			if line.divider != nil {
				continue
			}
			body = max(body, line.length.Ceil()+indent+2*padding)
		}
		if body == 0 {
			body = width - 2*b.side
		}
	}
	var p *image.Gray
	if target == width {
		p, err = framedPage(style, body)
		if err != nil {
			return nil, err
		}
	} else {
		if body > maxHeight {
			return nil, fmt.Errorf("слишком длинный текст")
		}
		p = whiteCanvas(target, body)
	}
	canvas := p
	ox, oy := b.side, b.top
	if opt.along {
		available = p.Rect.Dy() - b.top - b.bottom
		canvas = image.NewGray(image.Rect(0, 0, available, textHeight))
		draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
		ox, oy = 0, 0
	}
	d := font.Drawer{Dst: canvas, Src: image.Black}
	y := oy
	for _, line := range lines {
		if div := line.divider; div != nil {
			if err := div.paint(canvas, image.Rect(ox, y, ox+available, y+div.height)); err != nil {
				return nil, fmt.Errorf("разделитель: %w", err)
			}
			y += div.height
			continue
		}
		slack := available - line.length.Ceil() - indent - 2*padding
		x := ox + padding + alignmentOffset(line.align, slack)
		baseline := y + ascent
		y += step
		if line.box {
			drawBox(canvas, x, baseline-(size*7/10+box)/2, box)
		}
		d.Dot = fixed.P(x+indent, baseline)
		for _, g := range line.chars {
			d.Face = faces[g.style&(bold|italic)]
			start := d.Dot.X.Round()
			d.DrawString(string(g.char))
			end := d.Dot.X.Round()
			thickness := max(1, size/16)
			if g.style&underline != 0 {
				rule(canvas, start, end, baseline+max(1, size/10), thickness)
			}
			if g.style&strike != 0 {
				rule(canvas, start, end, baseline-size/3, thickness)
			}
		}
	}
	if opt.along {
		// Position the rotated block by the first non-empty paragraph.
		var blockAlign byte
		for _, line := range lines {
			if len(line.chars) > 0 {
				blockAlign = line.align
				break
			}
		}
		left := b.side + alignmentOffset(blockAlign, width-2*b.side-canvas.Rect.Dy())
		for y := 0; y < canvas.Rect.Dy(); y++ {
			for x := 0; x < canvas.Rect.Dx(); x++ {
				p.SetGray(left+canvas.Rect.Dy()-1-y, b.top+x, canvas.GrayAt(x, y))
			}
		}
	}
	return p, nil
}
func rule(dst *image.Gray, x, end, y, thickness int) {
	draw.Draw(dst, image.Rect(x, y, end, y+thickness), image.Black, image.Point{}, draw.Src)
}
