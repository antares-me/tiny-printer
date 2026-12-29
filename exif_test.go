package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func TestJPEGOrientation(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	copy(src.Pix, []byte{1, 2, 3, 4, 5, 6})
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for i, want := range []string{"123456", "321654", "654321", "456123", "142536", "415263", "635241", "362514"} {
			tag := make([]byte, 26)
			copy(tag, "II")
			if order == binary.BigEndian {
				copy(tag, "MM")
			}
			order.PutUint16(tag[2:], 42)
			order.PutUint32(tag[4:], 8)
			order.PutUint16(tag[8:], 1)
			order.PutUint16(tag[10:], 0x112)
			order.PutUint16(tag[12:], 3)
			order.PutUint32(tag[14:], 1)
			order.PutUint16(tag[18:], uint16(i+1))
			header := append([]byte{0xff, 0xd8, 0xff, 0xe1, 0, 34}, []byte("Exif\x00\x00")...)
			view := orientedPhoto{src, jpegOrientation(bytes.NewReader(append(header, tag...)))}
			var got []byte
			for y := 0; y < view.Bounds().Dy(); y++ {
				for x := 0; x < view.Bounds().Dx(); x++ {
					got = append(got, '0'+view.At(x, y).(color.Gray).Y)
				}
			}
			if string(got) != want {
				t.Fatalf("%v orientation %d: %s", order, i+1, got)
			}
		}
	}
}
