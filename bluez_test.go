package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

func TestMonitorPendingConnect(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ticks := make(chan time.Time, 2)
	ticks <- time.Now()
	ticks <- time.Now()
	polls := 0
	owned, err := monitor(ctx, nil, ticks, func() (bool, bool, error) {
		polls++
		return true, polls == 2, nil
	})
	if !owned || err != nil || polls != 2 {
		t.Fatalf("owned=%t err=%v polls=%d", owned, err, polls)
	}
}

func TestMonitorExistingConnection(t *testing.T) {
	for _, name := range []string{"org.bluez.Error.InProgress", "org.bluez.Error.AlreadyConnected"} {
		done := make(chan *dbus.Call, 1)
		done <- &dbus.Call{Err: dbus.Error{Name: name}}
		owned, err := monitor(context.Background(), done, nil, func() (bool, bool, error) { return true, true, nil })
		if owned || err != nil {
			t.Fatalf("%s: owned=%t err=%v", name, owned, err)
		}
	}
}

func TestMonitorTimeout(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	owned, err := monitor(ctx, nil, nil, nil)
	if !owned || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("owned=%t err=%v", owned, err)
	}
}

func TestDeviceReappearsDuringConnect(t *testing.T) {
	const dev dbus.ObjectPath = "/org/bluez/hci0/dev_AA_BB_CC_DD_EE_FF"

	var watch connectionWatch
	for _, ready := range []bool{false, true} {
		if c, s, err := watch.observe(nil, dev); err != nil || c || s {
			t.Fatalf("missing: %v %v %v", c, s, err)
		}
		o := objects{dev: {device: props{"Connected": dbus.MakeVariant(ready), "ServicesResolved": dbus.MakeVariant(ready)}}}
		c, s, err := watch.observe(o, dev)
		if err != nil || c != ready || s != ready {
			t.Fatalf("reappeared: %v %v %v", c, s, err)
		}

	}
}

func TestConnectFailureAfterDisappearance(t *testing.T) {
	var watch connectionWatch
	done := make(chan *dbus.Call, 1)
	ticks := make(chan time.Time, 1)
	ticks <- time.Now()
	failure := dbus.Error{Name: "org.bluez.Error.Failed", Body: []any{"le-connection-abort-by-local"}}
	_, err := monitor(context.Background(), done, ticks, func() (bool, bool, error) {
		done <- &dbus.Call{Err: failure}
		return watch.observe(nil, "/dev")
	})
	var remote dbus.Error
	if !errors.As(err, &remote) || remote.Name != failure.Name {
		t.Fatalf("lost Connect error: %v", err)
	}
}
