package main

import (
	"bytes"
	"fmt"
	"golang.org/x/sys/unix"
	"testing"
)

func TestDiscoverATT(t *testing.T) {
	replies := map[uint16][]byte{
		1: {5, 1, 1, 0, 0, 0x28, 2, 0, 3, 0x28, 3, 0, 1, 0xae, 4, 0, 3, 0x28},
		5: {5, 2, 5, 0, 0xfb, 0x34, 0x9b, 0x5f, 0x80, 0, 0, 0x80, 0, 0x10, 0, 0, 2, 0xae, 0, 0},
		6: {5, 1, 6, 0, 2, 0x29, 7, 0, 3, 0x28, 8, 0, 3, 0xae},
	}
	h, err := discoverATT(func(req []byte) ([]byte, error) {
		if len(req) != 5 || req[0] != 4 || !bytes.Equal(req[3:], []byte{255, 255}) {
			t.Fatalf("request %x", req)
		}
		return replies[le.Uint16(req[1:])], nil
	})
	if err != nil || h != (handles{control: 3, notify: 5, data: 8, cccd: 6}) {
		t.Fatalf("%+v %v", h, err)
	}
}

func TestRejectInvalidATT(t *testing.T) {
	for _, reply := range [][]byte{
		{5, 2, 1, 0, 0, 0},
		{5, 1, 0, 0, 0, 0},
		{5, 1, 1, 0, 1, 0xae, 2, 0, 2, 0xae, 3, 0, 3, 0x28, 4, 0, 2, 0x29, 5, 0, 3, 0xae},
		{5, 1, 1, 0, 1, 0xae, 2, 0, 0, 0x28, 3, 0, 2, 0xae, 4, 0, 2, 0x29, 5, 0, 3, 0xae},
	} {
		_, err := discoverATT(func(req []byte) ([]byte, error) {
			if req[1] != 1 {
				return nil, nil
			}
			return reply, nil
		})
		if err == nil {
			t.Fatalf("accepted %x", reply)
		}
	}
}

func TestMTU(t *testing.T) {
	for _, tc := range []struct {
		reply []byte
		want  int
	}{
		{nil, 23}, {[]byte{3, 185, 0}, 185}, {[]byte{3, 5, 2}, 247}, {[]byte{3, 12, 0}, 0},
	} {
		got, err := negotiateMTU(func(req []byte) ([]byte, error) {
			if !bytes.Equal(req, []byte{2, 247, 0}) {
				t.Fatalf("%x", req)
			}
			return tc.reply, nil
		})
		if got != tc.want || (err != nil) != (tc.want == 0) {
			t.Fatalf("%d %v", got, err)
		}
	}
}

func TestReconnectErrors(t *testing.T) {
	if !retryConnect(fmt.Errorf("L2CAP: %w", unix.ENOSYS)) || retryConnect(unix.EPERM) {
		t.Fatal("unexpected retry policy")
	}
}
