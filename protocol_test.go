package main

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestFrame(t *testing.T) {
	b := frame(0xa2, 0x5d)
	if !bytes.Equal(b, []byte{0x22, 0x21, 0xa2, 0, 1, 0, 0x5d, 0x94, 255}) {
		t.Fatalf("% x", b)
	}
	for _, v := range [][]byte{b, append(b[:7:7], 255)} {
		if p, ok := response(v, 0xa2); !ok || !bytes.Equal(p, []byte{93}) {
			t.Fatal(v)
		}
	}
	if _, ok := response(b[:7], 0xa2); ok {
		t.Fatal("truncated packet")
	}
}

type fake struct {
	commands, data, ack []byte
}

func (f *fake) write(data bool, b []byte) error {
	if data {
		f.data = append(f.data, b...)
	} else {
		f.commands = append(f.commands, b[2])
	}
	return nil
}
func (f *fake) wait(cmd byte, _ time.Duration) ([]byte, error) {
	if cmd == 0xa9 {
		return f.ack, nil
	}
	return make([]byte, 8), nil
}
func TestJob(t *testing.T) {
	p, _ := page(5)
	p.Pix[0], p.Pix[2], p.Pix[15] = 0, 0, 0
	f := &fake{ack: []byte{0}}
	if err := job(context.Background(), f, p, 93, 137, 0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.commands, []byte{0xa1, 0xa2, 0xa9, 0xad}) || len(f.data) != 4320 || f.data[0] != 5 || f.data[1] != 128 {
		t.Fatal("incorrect transfer")
	}
	f = &fake{ack: []byte{1}}
	if job(context.Background(), f, p, 93, 20, 0) == nil || len(f.data) != 0 {
		t.Fatal("ignored rejection")
	}
}
func TestRussian(t *testing.T) {
	p, err := renderText("Привет, Ёжик!\nПроверка печати", 28)
	if err != nil {
		t.Fatal(err)
	}
	monochrome(p, false)
	if bytes.Count(p.Pix, []byte{0}) < 100 {
		t.Fatal("empty page")
	}
}

func TestFragmentedStatus(t *testing.T) {
	payload := []byte{0, 1, 2, 3, 4, 5, 0, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	packet := frame(0xa1, payload...)
	for i := 1; i < len(packet); i++ {
		var buf replyBuffer
		if _, ok := buf.add(packet[:i], 0xa1); ok {
			t.Fatalf("early response at %d", i)
		}
		got, ok := buf.add(packet[i:], 0xa1)
		if !ok || !bytes.Equal(got, payload) {
			t.Fatalf("split %d: %x", i, got)
		}
	}
	var buf replyBuffer
	got, ok := buf.add(append(frame(0xab, 3), packet...), 0xa1)
	if !ok || !bytes.Equal(got, payload) {
		t.Fatal("missed second frame")
	}
}

func TestMXWW5Status(t *testing.T) {
	// Captured ATT notification on AE02, handle 0x000c.
	packet := []byte{0x1b, 0x0c, 0x00, 0x22, 0x21, 0xa1, 0x03, 0x0a, 0x00, 0x00, 0x00, 0x00, 0x5e, 0x17, 0x00, 0x00, 0x00, 0x03, 0x01, 0x00}
	want := []byte{0, 0, 0, 0x5e, 0x17, 0, 0, 0, 3, 1}
	b := packet[3:]
	for split := 0; split < len(b); split++ {
		var buf replyBuffer
		if _, ok := buf.add(b[:split], 0xa1); ok {
			t.Fatalf("early response at %d", split)
		}
		got, ok := buf.add(b[split:], 0xa1)
		if !ok || !bytes.Equal(got, want) {
			t.Fatalf("split %d: % X", split, got)
		}
	}
	b[len(b)-1] = 0x42
	if _, ok := response(b, 0xa1); ok {
		t.Fatal("unexpected trailer accepted")
	}
}

func TestMXWW5PrintReplies(t *testing.T) {
	// AE02 values captured after requesting a 90-row page and flushing it.
	for _, tc := range []struct {
		cmd          byte
		packet, want []byte
	}{
		{0xa9, []byte{0x22, 0x21, 0xa9, 0, 1, 0, 0, 0}, []byte{0}},
		{0xaa, []byte{0x22, 0x21, 0xaa, 0, 3, 0, 0, 5, 5, 0}, []byte{0, 5, 5}},
	} {
		var buf replyBuffer
		got, ok := buf.add(tc.packet, tc.cmd)
		if !ok || !bytes.Equal(got, tc.want) {
			t.Fatalf("%02X: % X", tc.cmd, got)
		}
	}
}
