package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"net"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// ATT uses fixed L2CAP channel 4 and a default MTU of 23 bytes.
type attLink struct {
	ctx   context.Context
	fd    int
	debug bool
	handles
}
type handles struct{ control, notify, data, cccd uint16 }

var le = binary.LittleEndian

func (a *attLink) poll(events int16, end time.Time) error {
	fds := []unix.PollFd{{Fd: int32(a.fd), Events: events}}
	for {
		if err := a.ctx.Err(); err != nil {
			return err
		}
		left := time.Until(end)
		if left <= 0 {
			return context.DeadlineExceeded
		}
		n, err := unix.Poll(fds, min(200, int(left/time.Millisecond)+1))
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		if fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			if err := a.socketError(); err != nil {
				return err
			}
			return fmt.Errorf("соединение BLE закрыто")
		}
		if fds[0].Revents&events != 0 {
			return nil
		}
	}
}
func (a *attLink) socketError() error {
	code, err := unix.GetsockoptInt(a.fd, unix.SOL_SOCKET, unix.SO_ERROR)
	if err != nil {
		return err
	}
	if code != 0 {
		return unix.Errno(code)
	}
	return nil
}
func (a *attLink) send(b []byte) error {
	end := time.Now().Add(5 * time.Second)
	for {
		if err := a.poll(unix.POLLOUT, end); err != nil {
			return err
		}
		n, err := unix.Write(a.fd, b)
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n != len(b) {
			return fmt.Errorf("неполная запись ATT")
		}
		return nil
	}
}
func (a *attLink) receive(end time.Time) ([]byte, error) {
	b := make([]byte, 517)
	for {
		if err := a.poll(unix.POLLIN, end); err != nil {
			return nil, err
		}
		n, err := unix.Read(a.fd, b)
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, fmt.Errorf("принтер отключился")
		}
		if a.debug && (b[0] == 0x1b || b[0] == 0x1d || b[0] == 1) {
			fmt.Fprintf(os.Stderr, "ATT RX % X\n", b[:n])
		}
		if b[0] == 2 && n == 3 {
			if err = a.send([]byte{3, 247, 0}); err != nil {
				return nil, err
			}
			continue
		}
		if b[0] == 0x1d {
			if err = a.send([]byte{0x1e}); err != nil {
				return nil, err
			}
		}
		return b[:n], nil
	}
}

func (a *attLink) request(req []byte) ([]byte, error) {
	if err := a.send(req); err != nil {
		return nil, err
	}
	end := time.Now().Add(6 * time.Second)
	for {
		b, err := a.receive(end)
		if err != nil {
			return nil, err
		}
		if b[0] == req[0]+1 {
			return b, nil
		}
		if b[0] == 1 && len(b) == 5 && b[1] == req[0] {
			if req[0] == 2 && b[4] == 6 {
				return nil, nil
			}
			if req[0] == 4 && b[4] == 0x0a {
				return nil, nil
			}
			return nil, fmt.Errorf("ATT запрос %02X, атрибут %04X, ошибка %02X", req[0], le.Uint16(b[2:]), b[4])
		}
	}
}

// Find Information returns UUIDs grouped by size. Never use a notification
// descriptor from a different characteristic or combine unrelated services.
func discoverATT(request func([]byte) ([]byte, error)) (handles, error) {
	var h handles
	var inNotify bool
	for start := 1; start <= 65535; {
		b, err := request([]byte{4, byte(start), byte(start >> 8), 255, 255})
		if err != nil {
			return handles{}, err
		}
		if b == nil {
			break
		}
		if len(b) < 6 || b[0] != 5 || (b[1] != 1 && b[1] != 2) {
			return handles{}, fmt.Errorf("ошибка формата ATT: % X", b)
		}
		step := 4
		if b[1] == 2 {
			step = 18
		}
		if (len(b)-2)%step != 0 {
			return handles{}, fmt.Errorf("неполная запись ATT")
		}
		for off := 2; off < len(b); off += step {
			id := le.Uint16(b[off:])
			if int(id) < start {
				return handles{}, fmt.Errorf("нарушен порядок атрибутов ATT")
			}
			start = int(id) + 1
			uuid := b[off+2 : off+step]
			if len(uuid) == 16 {
				if !bytes.Equal(uuid[:12], []byte{0xfb, 0x34, 0x9b, 0x5f, 0x80, 0, 0, 0x80, 0, 0x10, 0, 0}) || le.Uint16(uuid[14:]) != 0 {
					continue
				}
				uuid = uuid[12:14]
			}
			switch le.Uint16(uuid) {
			case 0x2800, 0x2801:
				h = handles{}
				inNotify = false
			case 0x2803:
				inNotify = false
			case 0xae01:
				h.control = id
			case 0xae02:
				h.notify = id
				h.cccd = 0
				inNotify = true
			case 0xae03:
				h.data = id
			case 0x2902:
				if inNotify {
					h.cccd = id
				}
			}
			if h.control != 0 && h.notify != 0 && h.data != 0 && h.cccd != 0 {
				return h, nil
			}
		}
	}
	return handles{}, fmt.Errorf("не найден полный набор AE01/AE02/AE03 и дескриптор уведомлений 2902")
}

func (a *attLink) write(data bool, b []byte) error {
	id := a.control
	if data {
		id = a.data
	} else if a.debug {
		fmt.Fprintf(os.Stderr, "ATT TX %04X: % X\n", id, b)
	}
	return a.send(append([]byte{0x52, byte(id), byte(id >> 8)}, b...))
}
func (a *attLink) wait(cmd byte, timeout time.Duration) ([]byte, error) {
	end := time.Now().Add(timeout)
	var parts replyBuffer
	for {
		b, err := a.receive(end)
		if err != nil {
			return nil, fmt.Errorf("ожидание %02X: %w", cmd, err)
		}
		if len(b) >= 3 && (b[0] == 0x1b || b[0] == 0x1d) && le.Uint16(b[1:]) == a.notify {
			if payload, ok := parts.add(b[3:], cmd); ok {
				return payload, nil
			}
		}
	}
}

func directBLE(ctx context.Context, address string, p *image.Gray, density byte, delay, timeout time.Duration, debug bool) error {
	mac, err := net.ParseMAC(address)
	if err != nil || len(mac) != 6 {
		return fmt.Errorf("для -direct укажите -device с публичным MAC-адресом")
	}
	a, err := dialATT(ctx, mac, timeout, debug)
	if err != nil {
		return err
	}
	defer unix.Close(a.fd)
	return a.run(p, density, delay)
}

func dialATT(ctx context.Context, mac net.HardwareAddr, timeout time.Duration, debug bool) (*attLink, error) {
	end := time.Now().Add(timeout)
	for attempt := 1; ; attempt++ {
		a, err := openATT(ctx, mac, end, debug)
		if err == nil || attempt >= 3 || !retryConnect(err) || time.Until(end) <= 2*time.Second {
			return a, err
		}
		if debug {
			fmt.Fprintf(os.Stderr, "%v. Повтор подключения через 2 с\n", err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func retryConnect(err error) bool {
	return errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EBUSY) || errors.Is(err, unix.ECONNABORTED) || errors.Is(err, unix.EALREADY)
}

func openATT(ctx context.Context, mac net.HardwareAddr, end time.Time, debug bool) (*attLink, error) {
	fd, err := unix.Socket(unix.AF_BLUETOOTH, unix.SOCK_SEQPACKET|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, unix.BTPROTO_L2CAP)
	if err != nil {
		return nil, fmt.Errorf("создание сокета Bluetooth: %w", err)
	}
	a := &attLink{ctx: ctx, fd: fd, debug: debug}
	if err = unix.Bind(fd, &unix.SockaddrL2{CID: 4, AddrType: unix.BDADDR_LE_PUBLIC}); err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("привязка L2CAP: %w", err)
	}
	if debug {
		fmt.Fprintf(os.Stderr, "L2CAP LE public %s, CID 4\n", mac)
	}
	err = unix.Connect(fd, &unix.SockaddrL2{CID: 4, AddrType: unix.BDADDR_LE_PUBLIC, Addr: [6]byte(mac)})
	if err == unix.EINPROGRESS {
		err = a.poll(unix.POLLOUT, end)
		if err == nil {
			err = a.socketError()
		}
	}
	if err != nil {
		unix.Close(fd)
		return nil, fmt.Errorf("соединение L2CAP: %w", err)
	}
	return a, nil
}

func negotiateMTU(request func([]byte) ([]byte, error)) (int, error) {
	b, err := request([]byte{2, 247, 0})
	if err != nil {
		return 0, err
	}
	if b == nil {
		return 23, nil
	}
	if len(b) != 3 || b[0] != 3 || le.Uint16(b[1:]) < 23 {
		return 0, fmt.Errorf("некорректный ответ MTU: % X", b)
	}
	return min(247, int(le.Uint16(b[1:]))), nil
}

func (a *attLink) run(p *image.Gray, density byte, delay time.Duration) error {
	debug := a.debug
	mtu, err := negotiateMTU(a.request)
	if err != nil {
		return fmt.Errorf("согласование ATT MTU: %w", err)
	}
	if debug {
		fmt.Fprintf(os.Stderr, "Соединение установлено, ATT MTU=%d, поиск характеристик\n", mtu)
	}
	a.handles, err = discoverATT(a.request)
	if err != nil {
		return fmt.Errorf("поиск ATT: %w", err)
	}
	if debug {
		fmt.Fprintf(os.Stderr, "AE01=%04X AE02=%04X AE03=%04X CCCD=%04X\n", a.control, a.notify, a.data, a.cccd)
	}
	if _, err = a.request([]byte{0x12, byte(a.cccd), byte(a.cccd >> 8), 1, 0}); err != nil {
		return fmt.Errorf("включение уведомлений ATT: %w", err)
	}
	select {
	case <-a.ctx.Done():
		return a.ctx.Err()
	case <-time.After(200 * time.Millisecond):
	}
	return job(a.ctx, a, p, density, min(120, mtu-3), delay)
}
