package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type settings struct {
	Device string `json:"device"`
}

func macAddress(s string) (string, error) {
	m, e := net.ParseMAC(strings.TrimSpace(s))
	if e != nil || len(m) != 6 {
		return "", fmt.Errorf("укажите публичный MAC вида AA:BB:CC:DD:EE:FF")
	}
	return strings.ToUpper(m.String()), nil
}
func settingsPath() (string, error) {
	dir, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(dir, "tp", "config.json"), nil
}
func loadDevice() (string, error) {
	path, e := settingsPath()
	if e != nil {
		return "", e
	}
	exe, e := os.Executable()
	if e != nil {
		return "", e
	}
	for _, name := range []string{path, filepath.Join(filepath.Dir(exe), "tp.json")} {
		data, e := os.ReadFile(name)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return "", e
		}
		var s settings
		if e = json.Unmarshal(data, &s); e != nil {
			return "", fmt.Errorf("%s: %w", name, e)
		}
		return macAddress(s.Device)
	}
	return "MXW-W5", nil
}
func saveDevice(addr string) error {
	mac, e := macAddress(addr)
	if e != nil {
		return e
	}
	path, e := settingsPath()
	if e != nil {
		return e
	}
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "config-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(settings{mac})
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	fmt.Println("Сохранён принтер", mac)
	return nil
}
