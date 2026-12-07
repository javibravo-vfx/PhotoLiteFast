package main

import (
	"os"
	"path/filepath"
	"testing"
)

func sampleState() windowState {
	return windowState{Version: 1, Monitor: `\\.\DISPLAY2`, WorkX: -1920, WorkY: 0, WorkWidth: 1920, WorkHeight: 1040, X: 100, Y: 90, Width: 1200, Height: 800, DPI: 96, Maximized: true}
}
func TestWindowStateRoundtrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "PhotoLiteFast.window.json")
	s := sampleState()
	if !writeWindowState(p, s) || loadWindowState(p) != s {
		t.Fatal("roundtrip")
	}
	s.Maximized = false
	s.X = 400
	if !writeWindowState(p, s) || loadWindowState(p) != s {
		t.Fatal("replacement")
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Fatal("temporary file left behind")
	}
}
func TestWindowStateBadData(t *testing.T) {
	p := filepath.Join(t.TempDir(), "PhotoLiteFast.window.json")
	if loadWindowState(p).valid() {
		t.Fatal("missing file")
	}
	for _, data := range []string{`{`, `{"version":1,"dpi":0}`, `{"version":2,"monitor":"display","dpi":96,"width":800,"height":800}`} {
		if err := os.WriteFile(p, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if loadWindowState(p).valid() {
			t.Fatal("bad data accepted")
		}
	}
	if writeWindowState(p, windowState{}) {
		t.Fatal("invalid write")
	}
}
func TestWindowStateSameMonitor(t *testing.T) {
	s := sampleState()
	r := restoreStateRect(s, stateRect{-1920, 0, 1920, 1040}, 96, true)
	if r != (stateRect{-1820, 90, 1200, 800}) {
		t.Fatal(r)
	}
	// A snapped window can include the invisible Win32 border.
	s.X = -8
	s.Y = 0
	s.Width = 976
	r = restoreStateRect(s, stateRect{-1920, 0, 1920, 1040}, 96, true)
	if r.X != -1928 || r.W != 976 {
		t.Fatal(r)
	}
}
func TestWindowStateDisconnected(t *testing.T) {
	s := sampleState()
	s.X = 900
	s.Y = 700
	r := restoreStateRect(s, stateRect{0, 0, 1280, 680}, 96, false)
	if r != (stateRect{80, 0, 1200, 680}) {
		t.Fatal(r)
	}
}
func TestWindowStateDPI(t *testing.T) {
	s := sampleState()
	r := restoreStateRect(s, stateRect{1920, 0, 2560, 1400}, 144, true)
	if r != (stateRect{2070, 135, 1800, 1200}) {
		t.Fatal(r)
	}
}
func TestWindowStateMovedDisplay(t *testing.T) {
	s := sampleState()
	r := restoreStateRect(s, stateRect{1920, -300, 1920, 1040}, 96, true)
	if r != (stateRect{2020, -210, 1200, 800}) {
		t.Fatal(r)
	}
}
