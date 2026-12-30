package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

//go:embed gui.tcl
var guiSource string

//go:embed photos.tcl
var photoSource string

//go:embed editor.tcl
var editorSource string

//go:embed columns.tcl
var columnsSource string

//go:embed draft.tcl
var draftSource string

func launchGUI(device string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "tp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for name := range borders {
		if name == "none" {
			continue
		}
		art, e := frameFiles.ReadFile("frames/" + name + ".png")
		if e != nil {
			return e
		}
		if e = os.WriteFile(filepath.Join(dir, name+".png"), art, 0600); e != nil {
			return e
		}
	}
	if err = os.WriteFile(filepath.Join(dir, "photos.tcl"), []byte(photoSource), 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "draft.tcl"), []byte(draftSource), 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "editor.tcl"), []byte(editorSource), 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "columns.tcl"), []byte(columnsSource), 0600); err != nil {
		return err
	}
	script := filepath.Join(dir, "gui.tcl")
	if err = os.WriteFile(script, []byte(guiSource+"\n"), 0600); err != nil {
		return err
	}
	cmd := exec.Command("wish", script, exe, device, dir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		return fmt.Errorf("для окна требуются Tk (wish) и графическая сессия: %w", err)
	}
	return nil
}
