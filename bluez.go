package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	adapter = "org.bluez.Adapter1"
	device  = "org.bluez.Device1"
	char    = "org.bluez.GattCharacteristic1"
	changes = "org.freedesktop.DBus.Properties"
)

type props = map[string]dbus.Variant
type objects = map[dbus.ObjectPath]map[string]props
type radio struct {
	debug                 bool
	scanning              dbus.ObjectPath
	address               string
	ctx                   context.Context
	bus                   *dbus.Conn
	control, notify, data dbus.ObjectPath
	events                chan *dbus.Signal
}

func (r *radio) call(path dbus.ObjectPath, method string, args ...any) *dbus.Call {
	ctx, cancel := context.WithTimeout(r.ctx, 20*time.Second)
	defer cancel()
	return r.bus.Object("org.bluez", path).CallWithContext(ctx, method, 0, args...)
}
func (r *radio) cleanup(path dbus.ObjectPath, method string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.bus.Object("org.bluez", path).CallWithContext(ctx, method, 0)
}
func (r *radio) list() (objects, error) {
	ctx, cancel := context.WithTimeout(r.ctx, 20*time.Second)
	defer cancel()
	return r.snapshot(ctx)
}

func (r *radio) snapshot(ctx context.Context) (objects, error) {
	var o objects
	err := r.bus.Object("org.bluez", "/").CallWithContext(ctx, "org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&o)
	return o, err
}

func (r *radio) discover(scan bool, target string) (dbus.ObjectPath, bool, error) {
	o, err := r.list()
	if err != nil {
		return "", false, err
	}
	var a dbus.ObjectPath
	for path, v := range o {
		if v[adapter]["Powered"].Value() == true && (a == "" || path < a) {
			a = path
		}
	}
	if a == "" {
		return "", false, fmt.Errorf("нет включённого Bluetooth-адаптера")
	}
	if err = r.call(a, adapter+".SetDiscoveryFilter", props{"Transport": dbus.MakeVariant("le")}).Err; err != nil {
		return "", false, err
	}
	if err = r.call(a, adapter+".StartDiscovery").Err; err != nil {
		return "", false, err
	}
	r.scanning = a
	seen := map[dbus.ObjectPath]bool{}
	end := time.Now().Add(8 * time.Second)
	for {
		o, err = r.list()
		if err != nil {
			return "", false, err
		}
		var match dbus.ObjectPath
		for path, v := range o {
			d := v[device]
			if d["Adapter"].Value() != a {
				continue
			}
			name, _ := d["Name"].Value().(string)
			addr, _ := d["Address"].Value().(string)
			if name == "" {
				name, _ = d["Alias"].Value().(string)
			}
			live := d["RSSI"].Value() != nil || d["Connected"].Value() == true
			if scan && live && !seen[path] {
				fmt.Printf("%s  %s\n", addr, name)
				seen[path] = true
			}
			if !scan && live && (strings.EqualFold(addr, target) || strings.EqualFold(name, target)) {
				if match != "" {
					return "", false, fmt.Errorf("несколько принтеров, укажите -device MAC")
				}
				match = path
			}
		}
		if match != "" {
			d := o[match][device]
			r.address, _ = d["Address"].Value().(string)
			if r.debug {
				fmt.Fprintf(os.Stderr, "BlueZ %s: %v, RSSI=%v, Connected=%v, ServicesResolved=%v\n", match, d["AddressType"].Value(), d["RSSI"].Value(), d["Connected"].Value(), d["ServicesResolved"].Value())
			}
			return match, o[match][device]["Connected"].Value() == true, nil
		}
		if time.Now().After(end) {
			break
		}
		select {
		case <-r.ctx.Done():
			return "", false, r.ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	if scan {
		return "", false, nil
	}
	return "", false, fmt.Errorf("%s не найден, проверьте -scan", target)
}

func (r *radio) stopScan() {
	if r.scanning != "" {
		r.cleanup(r.scanning, adapter+".StopDiscovery")
		r.scanning = ""
	}
}

// BlueZ may resolve GATT before Connect finishes. Check both properties
// before cancelling the outstanding request or retrying it.
func monitor(ctx context.Context, done <-chan *dbus.Call, ticks <-chan time.Time, state func() (bool, bool, error)) (bool, error) {
	owned := true
	for {
		select {
		case <-ctx.Done():
			return owned, ctx.Err()
		case reply := <-done:
			if reply.Err == nil {
				return owned, nil
			}
			var e dbus.Error
			if errors.As(reply.Err, &e) && (e.Name == "org.bluez.Error.InProgress" || e.Name == "org.bluez.Error.AlreadyConnected") {
				owned = false
				done = nil
			} else {
				return owned, reply.Err
			}
		case <-ticks:
		}
		connected, resolved, err := state()
		if err != nil {
			return owned, err
		}
		if connected && resolved {
			return owned, nil
		}
	}
}

// A temporary Device1 can disappear while Connect is still outstanding.
// Query the object manager, which remains available across device removal.
type connectionWatch struct {
	last string
}

func (w *connectionWatch) observe(o objects, dev dbus.ObjectPath) (bool, bool, error) {
	d, ok := o[dev][device]
	if !ok {
		w.last = "BlueZ временно не видит объект Device1"
		return false, false, nil
	}

	connected, resolved := d["Connected"].Value() == true, d["ServicesResolved"].Value() == true
	w.last = fmt.Sprintf("Connected=%t, ServicesResolved=%t", connected, resolved)
	return connected, resolved, nil
}

func (r *radio) connect(dev dbus.ObjectPath, timeout time.Duration) (bool, error) {
	ctx, cancel := context.WithTimeout(r.ctx, timeout)
	defer cancel()
	obj := r.bus.Object("org.bluez", dev)
	pending := obj.GoWithContext(ctx, device+".Connect", 0, nil)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	var watch connectionWatch
	owned, err := monitor(ctx, pending.Done, ticker.C, func() (bool, bool, error) {
		o, e := r.snapshot(ctx)
		if e != nil {
			if ctx.Err() != nil {
				return false, false, ctx.Err()
			}
			// A failed diagnostic read must not replace the Connect result.
			if r.debug {
				fmt.Fprintf(os.Stderr, "Не удалось обновить список BlueZ: %v\n", e)
			}
			return false, false, nil
		}
		prev := watch.last
		connected, resolved, e := watch.observe(o, dev)
		if r.debug && watch.last != prev {
			fmt.Fprintln(os.Stderr, watch.last)
		}
		return connected, resolved, e
	})
	var remote dbus.Error
	if errors.As(err, &remote) {
		err = fmt.Errorf("Device1.Connect (%s): %w", remote.Name, err)
	} else if errors.Is(err, context.DeadlineExceeded) {
		if watch.last == "" {
			watch.last = "нет данных о состоянии"
		}
		err = fmt.Errorf("BlueZ не завершил Connect за %s (%s): %w", timeout, watch.last, err)
	}
	return owned, err
}

func (r *radio) open(scan bool, target string, timeout time.Duration) (dbus.ObjectPath, bool, error) {
	defer r.stopScan()
	for attempt := 1; ; attempt++ {
		dev, connected, err := r.discover(scan, target)
		if err != nil || scan || connected {
			return dev, false, err
		}
		// Try with discovery running first, then with scanning stopped for
		// controllers that cannot scan and connect concurrently.
		if attempt == 2 {
			r.stopScan()
		}
		if r.debug {
			fmt.Fprintf(os.Stderr, "Connect %d/2, поиск активен: %t\n", attempt, r.scanning != "")
		}
		owned, err := r.connect(dev, timeout)
		if err == nil {
			return dev, owned, nil
		}
		r.stopScan()
		if owned && (errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)) {
			r.cleanup(dev, device+".Disconnect")
		}
		if attempt == 2 || !owned || r.ctx.Err() != nil {
			return "", false, fmt.Errorf("подключение: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Подключение: %v. Повторный поиск принтера…\n", err)
		if r.address != "" {
			target = r.address
		}
		select {
		case <-r.ctx.Done():
			return "", false, r.ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func (r *radio) resolve(dev dbus.ObjectPath) (int, error) {
	for end := time.Now().Add(12 * time.Second); time.Now().Before(end); {
		o, err := r.list()
		if err != nil {
			return 0, err
		}
		if o[dev][device]["ServicesResolved"].Value() == true {
			for service, v := range o {
				s := v["org.bluez.GattService1"]
				if s["Device"].Value() != dev {
					continue
				}
				var ctrl, notify, data dbus.ObjectPath
				for path, entry := range o {
					c := entry[char]
					if c["Service"].Value() != service {
						continue
					}
					switch c["UUID"].Value() {
					case "0000ae01-0000-1000-8000-00805f9b34fb":
						ctrl = path
					case "0000ae02-0000-1000-8000-00805f9b34fb":
						notify = path
					case "0000ae03-0000-1000-8000-00805f9b34fb":
						data = path
					}
				}
				if ctrl != "" && notify != "" && data != "" {
					r.control, r.notify, r.data = ctrl, notify, data
					mtu, _ := o[data][char]["MTU"].Value().(uint16)
					return min(180, max(20, int(mtu)-3)), nil
				}
			}
		}
		select {
		case <-r.ctx.Done():
			return 0, r.ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return 0, fmt.Errorf("не найдены характеристики V5X AE01/AE02/AE03")
}

func (r *radio) write(data bool, b []byte) error {
	path := r.control
	if data {
		path = r.data
	}
	return r.call(path, char+".WriteValue", b, props{"type": dbus.MakeVariant("command")}).Err
}

func (r *radio) wait(cmd byte, timeout time.Duration) ([]byte, error) {
	var parts replyBuffer
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return nil, r.ctx.Err()
		case <-timer.C:
			return nil, fmt.Errorf("нет ответа %02X за %s", cmd, timeout)
		case event, ok := <-r.events:
			if !ok {
				return nil, fmt.Errorf("соединение D-Bus закрыто")
			}
			if event.Path != r.notify || len(event.Body) < 2 || event.Body[0] != char {
				continue
			}
			values, _ := event.Body[1].(props)
			b, _ := values["Value"].Value().([]byte)
			if payload, valid := parts.add(b, cmd); valid {
				return payload, nil
			}
		}
	}
}

func bluetooth(ctx context.Context, scan bool, target string, p *image.Gray, density byte, delay, timeout time.Duration, debug bool) error {
	bus, err := dbus.ConnectSystemBus()
	if err != nil {
		return fmt.Errorf("системная шина D-Bus: %w", err)
	}
	defer bus.Close()
	r := &radio{debug: debug, ctx: ctx, bus: bus, events: make(chan *dbus.Signal, 64)}
	dev, owned, err := r.open(scan, target, timeout)
	if err != nil || scan {
		return err
	}
	if owned {
		defer r.cleanup(dev, device+".Disconnect")
	}
	chunk, err := r.resolve(dev)
	if err != nil {
		return err
	}
	bus.Signal(r.events)
	defer bus.RemoveSignal(r.events)
	if err = bus.AddMatchSignalContext(ctx, dbus.WithMatchSender("org.bluez"), dbus.WithMatchObjectPath(r.notify), dbus.WithMatchInterface(changes), dbus.WithMatchMember("PropertiesChanged")); err != nil {
		return err
	}
	if err = r.call(r.notify, char+".StartNotify").Err; err != nil {
		return err
	}
	defer r.cleanup(r.notify, char+".StopNotify")
	return job(ctx, r, p, density, chunk, delay)
}
