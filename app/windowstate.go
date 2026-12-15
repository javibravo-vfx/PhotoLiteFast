package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// Window placement and viewer wheel preference; no filenames or user history.
type windowState struct {
	Version    int    `json:"version"`
	Monitor    string `json:"monitor"`
	WorkX      int    `json:"work_x"`
	WorkY      int    `json:"work_y"`
	WorkWidth  int    `json:"work_width"`
	WorkHeight int    `json:"work_height"`
	X          int    `json:"x"` // relative to the monitor work area, physical pixels
	Y          int    `json:"y"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	DPI        int    `json:"dpi"`
	Maximized  bool   `json:"maximized"`
	WheelNavigate bool `json:"wheel_navigate,omitempty"`
}
type stateRect struct{ X, Y, W, H int }

func (s windowState) valid() bool {
	return s.Version == 1 && len(s.Monitor) > 0 && len(s.Monitor) <= 128 && s.DPI >= 48 && s.DPI <= 960 &&
		s.Width >= 100 && s.Width <= 100000 && s.Height >= 100 && s.Height <= 100000 &&
		s.WorkWidth > 0 && s.WorkWidth <= 100000 && s.WorkHeight > 0 && s.WorkHeight <= 100000 &&
		s.X >= -100000 && s.X <= 100000 && s.Y >= -100000 && s.Y <= 100000 &&
		s.WorkX >= -100000 && s.WorkX <= 100000 && s.WorkY >= -100000 && s.WorkY <= 100000
}
func loadWindowState(path string) (s windowState) {
	if path == "" {
		return
	}
	f, e := os.Open(path)
	if e != nil {
		return
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 4097))
	if e != nil || len(b) > 4096 || json.Unmarshal(b, &s) != nil || !s.valid() {
		return windowState{}
	}
	return
}
func writeWindowState(path string, s windowState) bool {
	if path == "" || !s.valid() {
		return false
	}
	b, e := json.Marshal(s)
	if e != nil {
		return false
	}
	// Replace using a temporary sibling. Never fall back to AppData.
	f, e := os.CreateTemp(filepath.Dir(path), ".PhotoLiteFast-window-*")
	if e != nil {
		return false
	}
	name := f.Name()
	defer os.Remove(name)
	_, e = f.Write(append(b, '\n'))
	closeErr := f.Close()
	if e != nil || closeErr != nil {
		return false
	}
	return os.Rename(name, path) == nil
}
func scaleState(v, oldDPI, newDPI int) int {
	if v < 0 {
		return -scaleState(-v, oldDPI, newDPI)
	}
	return (v*newDPI + oldDPI/2) / oldDPI
}
func boundState(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
func restoreStateRect(s windowState, work stateRect, newDPI int, sameMonitor bool) stateRect {
	if newDPI < 48 || newDPI > 960 {
		newDPI = s.DPI
	}
	r := stateRect{work.X + scaleState(s.X, s.DPI, newDPI), work.Y + scaleState(s.Y, s.DPI, newDPI), scaleState(s.Width, s.DPI, newDPI), scaleState(s.Height, s.DPI, newDPI)}
	// Preserve exact placement (including Windows' invisible resize borders and
	// deliberate spanning) on unchanged monitor geometry. Keep title reachable.
	if sameMonitor && work.W == s.WorkWidth && work.H == s.WorkHeight && newDPI == s.DPI &&
		r.X+r.W >= work.X+80 && r.X <= work.X+work.W-80 && r.Y >= work.Y-16 && r.Y <= work.Y+work.H-32 {
		return r
	}
	// A different display, scaling or resolution: fit entirely into usable area.
	r.W = boundState(r.W, 1, work.W)
	r.H = boundState(r.H, 1, work.H)
	r.X = boundState(r.X, work.X, work.X+work.W-r.W)
	r.Y = boundState(r.Y, work.Y, work.Y+work.H-r.H)
	return r
}
