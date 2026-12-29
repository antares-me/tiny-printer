package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"io"
)

// Only inspect metadata segments before the first JPEG scan.
func jpegOrientation(input io.Reader) int {
	r := bufio.NewReader(input)
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil || header != [2]byte{0xff, 0xd8} {
		return 1
	}
	for {
		prefix, err := r.ReadByte()
		if err != nil || prefix != 0xff {
			return 1
		}
		marker, err := r.ReadByte()
		for marker == 0xff && err == nil {
			marker, err = r.ReadByte()
		}
		if err != nil || marker == 0xda || marker == 0xd9 {
			return 1
		}
		if marker == 1 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if _, err = io.ReadFull(r, header[:]); err != nil {
			return 1
		}
		size := int(binary.BigEndian.Uint16(header[:])) - 2
		if size < 0 {
			return 1
		}
		if marker != 0xe1 {
			if _, err := io.CopyN(io.Discard, r, int64(size)); err != nil {
				return 1
			}
			continue
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(r, data); err != nil {
			return 1
		}
		if bytes.HasPrefix(data, []byte("Exif\x00\x00")) {
			return tiffOrientation(data[6:])
		}
	}
}

func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	offset := int64(order.Uint32(data[4:8]))
	if order.Uint16(data[2:4]) != 42 || offset < 8 || offset+2 > int64(len(data)) {
		return 1
	}
	entries := int(order.Uint16(data[offset:]))
	data = data[offset+2:]
	for i := 0; i < entries && len(data) >= 12; i++ {
		if order.Uint16(data) == 0x112 && order.Uint16(data[2:]) == 3 && order.Uint32(data[4:]) == 1 {
			n := int(order.Uint16(data[8:]))
			if n >= 1 && n <= 8 {
				return n
			}
		}
		data = data[12:]
	}
	return 1
}

type orientedPhoto struct {
	image.Image
	orientation int
}

func (p orientedPhoto) Bounds() image.Rectangle {
	r := p.Image.Bounds()
	if p.orientation >= 5 {
		return image.Rect(0, 0, r.Dy(), r.Dx())
	}
	return image.Rect(0, 0, r.Dx(), r.Dy())
}
func (p orientedPhoto) At(x, y int) color.Color {
	r := p.Image.Bounds()
	w, h := r.Dx(), r.Dy()
	switch p.orientation {
	case 2:
		x = w - 1 - x
	case 3:
		x, y = w-1-x, h-1-y
	case 4:
		y = h - 1 - y
	case 5:
		x, y = y, x
	case 6:
		x, y = y, h-1-x
	case 7:
		x, y = w-1-y, h-1-x
	case 8:
		x, y = w-1-y, x
	}
	return p.Image.At(r.Min.X+x, r.Min.Y+y)
}
