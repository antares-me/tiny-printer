package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"time"
)

func frame(cmd byte, data ...byte) []byte {
	b := []byte{0x22, 0x21, cmd, 0, byte(len(data)), byte(len(data) >> 8)}
	var crc byte
	for _, v := range data {
		crc ^= v
		for i := 0; i < 8; i++ {
			if crc&128 != 0 {
				crc = crc<<1 ^ 7
			} else {
				crc <<= 1
			}
		}
	}
	return append(append(b, data...), crc, 255)
}

func response(b []byte, cmd byte) ([]byte, bool) {
	if len(b) < 7 || b[0] != 0x22 || b[1] != 0x21 || b[2] != cmd {
		return nil, false
	}
	n := int(binary.LittleEndian.Uint16(b[4:]))
	// MXW-W5 notifications can have a single 00 after the declared
	// payload. The longer form still requires the final FF.
	switch len(b) {
	case n + 7:
		if b[n+6] != 0xff && b[n+6] != 0x00 {
			return nil, false
		}
	case n + 8:
		if b[n+7] != 0xff {
			return nil, false
		}
	default:
		return nil, false
	}
	return b[6 : 6+n], true
}

// A printer reply can span several BLE notifications.
type replyBuffer []byte

func (buf *replyBuffer) add(part []byte, cmd byte) ([]byte, bool) {
	*buf = append(*buf, part...)
	prefix := []byte{0x22, 0x21, cmd}
	for {
		i := bytes.Index(*buf, prefix)
		if i < 0 {
			if len(*buf) > 2 {
				*buf = (*buf)[len(*buf)-2:]
			}
			return nil, false
		}
		b := (*buf)[i:]
		*buf = b
		if len(b) < 6 {
			return nil, false
		}
		n := int(binary.LittleEndian.Uint16(b[4:]))
		if n <= 512 {
			if len(b) < n+7 {
				return nil, false
			}
			for _, size := range []int{n + 8, n + 7} {
				if len(b) >= size {
					if payload, ok := response(b[:size], cmd); ok {
						return payload, true
					}
				}
			}
			if len(b) == n+7 {
				return nil, false
			}
		}
		*buf = b[1:]
	}
}

func pack(p *image.Gray) []byte {
	data := make([]byte, len(p.Pix)/8)
	for i, c := range p.Pix {
		if c == 0 {
			data[i/8] |= 1 << (i % 8)
		}
	}
	return data
}

type link interface {
	write(data bool, b []byte) error
	wait(cmd byte, timeout time.Duration) ([]byte, error)
}

func battery(state []byte) (int, bool) {
	if len(state) < 7 || state[3] > 100 {
		return 0, false
	}
	return int(state[3]), true
}

func job(ctx context.Context, l link, p *image.Gray, density byte, chunk int, delay time.Duration) error {
	if err := l.write(false, frame(0xa1, 0)); err != nil {
		return err
	}
	state, err := l.wait(0xa1, 6*time.Second)
	if err != nil {
		return err
	}
	fmt.Printf("Статус A1: % X\n", state)
	if charge, ok := battery(state); ok {
		fmt.Printf("Заряд ≈ %d%%\n", charge)
	} else {
		fmt.Println("Заряд неизвестен")
	}
	if len(state) < 7 {
		return fmt.Errorf("неизвестный формат статуса")
	}
	if state[6] != 0 {
		return fmt.Errorf("принтер сообщил об ошибке %02X, проверьте бумагу, температуру и заряд", state[6])
	}
	if state[0] != 0 {
		return fmt.Errorf("принтер занят или не готов (%02X)", state[0])
	}
	if p == nil {
		return nil
	}
	if err = l.write(false, frame(0xa2, density)); err != nil {
		return err
	}
	h := p.Rect.Dy()
	if err = l.write(false, frame(0xa9, byte(h), byte(h>>8), 48, 0)); err != nil {
		return err
	}
	ack, err := l.wait(0xa9, 6*time.Second)
	if err != nil {
		return err
	}
	if len(ack) == 0 || ack[0] != 0 {
		return fmt.Errorf("принтер отклонил задание A9 (% X)", ack)
	}
	data := pack(p)
	lastPercent := -1
	for i := 0; i < len(data); i += chunk {
		if err = l.write(true, data[i:min(i+chunk, len(data))]); err != nil {
			return fmt.Errorf("передача на байте %d: %w", i, err)
		}
		percent := min(i+chunk, len(data)) * 100 / len(data)
		if percent != lastPercent {
			fmt.Printf("Передано %d%%\n", percent)
			lastPercent = percent
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	if err = l.write(false, frame(0xad, 0)); err != nil {
		return err
	}
	fmt.Println("Принтер завершает печать…")
	if _, err = l.wait(0xaa, 45*time.Second); err != nil {
		return fmt.Errorf("данные переданы, завершение не подтверждено: %w", err)
	}
	fmt.Println("Принтер подтвердил завершение задания.")
	return nil
}
