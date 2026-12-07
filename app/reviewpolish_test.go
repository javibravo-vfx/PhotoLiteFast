package main

import (
	"math"
	"path/filepath"
	"testing"
)

func TestV24EraserSweep(t *testing.T) {
	m := mark{Kind: "pen", Points: []reviewPoint{{50, 0}, {50, 100}}, Width: 4}
	if !sweepHits(m, reviewPoint{0, 50}, reviewPoint{100, 50}, 7) {
		t.Fatal("skipped crossing")
	}
	if sweepHits(m, reviewPoint{0, 120}, reviewPoint{100, 120}, 7) {
		t.Fatal("false hit")
	}
	box := mark{Kind: "box", Points: []reviewPoint{{20, 20}, {80, 80}}, Width: 2}
	if sweepHits(box, reviewPoint{30, 50}, reviewPoint{70, 50}, 3) {
		t.Fatal("interior is not ink")
	}
	if !sweepHits(box, reviewPoint{0, 50}, reviewPoint{100, 50}, 3) {
		t.Fatal("missed box edge")
	}
}
func TestV24CutPen(t *testing.T) {
	m := mark{Kind: "pen", Points: []reviewPoint{{0, 0}, {100, 0}}, Width: 4, Color: 3}
	parts := cutPen(m, reviewPoint{50, -20}, reviewPoint{50, 20}, 8)
	if len(parts) != 2 {
		t.Fatal(parts)
	}
	if math.Abs(parts[0].Points[len(parts[0].Points)-1].X-40) > 1e-4 || math.Abs(parts[1].Points[0].X-60) > 1e-4 {
		t.Fatal(parts)
	}
	if parts[0].Points[0] != m.Points[0] || parts[1].Points[len(parts[1].Points)-1] != m.Points[1] {
		t.Fatal("lost endpoints")
	}
	if len(cutPen(m, reviewPoint{-10, 0}, reviewPoint{110, 0}, 8)) != 0 {
		t.Fatal("full erasure")
	}
	if len(cutPen(m, reviewPoint{-10, 40}, reviewPoint{110, 40}, 8)) != 1 {
		t.Fatal("non intersecting stroke")
	}
}
func TestV24SplitHistory(t *testing.T) {
	d := reviewDoc{Version: 1}
	m := mark{Kind: "pen", Points: []reviewPoint{{0, 0}, {100, 0}}, Width: 4}
	d.add(m)
	d.rememberSaved()
	d.change(cutPen(m, reviewPoint{50, -10}, reviewPoint{50, 10}, 5))
	if !d.dirty || len(d.Marks) != 2 {
		t.Fatal("split not dirty")
	}
	if !d.back() || d.dirty || len(d.Marks) != 1 {
		t.Fatal("undo")
	}
	if !d.forward() || !d.dirty || len(d.Marks) != 2 {
		t.Fatal("redo")
	}
}
func TestV24FontBadgeRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frame.png")
	d := reviewDoc{Version: 1}
	m := mark{Kind: "pin", Points: []reviewPoint{{12, 15}}, Text: "Fix highlights", FontSize: 24, Width: 4, Number: 12, Font: "script", PinStyle: "solid", PinFill: 0xffffff + 1}
	d.add(m)
	if e := writeNotes(path, &d); e != nil {
		t.Fatal(e)
	}
	loaded, e := readNotes(path)
	if e != nil || loaded == nil || !sameMarks(d.Marks, loaded.Marks) {
		t.Fatal(loaded, e)
	}
	m.Font = "hand"
	loaded.replace(0, m)
	if !loaded.dirty {
		t.Fatal("font style not dirty")
	}
	if !loaded.back() || loaded.dirty {
		t.Fatal("font undo")
	}
	loaded.clear()
	if e := writeNotes(path, loaded); e != nil {
		t.Fatal(e)
	}
	if q, e := readNotes(path); q != nil || e != nil {
		t.Fatal("empty sidecar", q, e)
	}
}
func TestV24LegacyDefaultsAndContrast(t *testing.T) {
	m := mark{Kind: "pin", Points: []reviewPoint{{10, 10}}, Width: 2, FontSize: 20, Number: 1}
	v := m
	v.Font = "clean"
	v.PinStyle = "ring"
	if !sameMarks([]mark{m}, []mark{v}) {
		t.Fatal("legacy default differs")
	}
	if pinTextColor(0xffffff) != 0x151515 || pinTextColor(0) != 0xffffff {
		t.Fatal("contrast")
	}
	for n := 1; n <= 1000; n++ {
		m.Number = n
		if pinNumberSize(m) <= 0 || pinNumberSize(m) > .88*m.FontSize+1e-8 {
			t.Fatal(n)
		}
	}
}
func TestV24SimplifyAndInk(t *testing.T) {
	p := []reviewPoint{{0, 0}, {1, .01}, {2, -.01}, {3, 0}, {4, 0}, {4, 4}, {4, 8}}
	q := simplifyInk(p, 4)
	if len(q) >= len(p) || q[0] != p[0] || q[len(q)-1] != p[len(p)-1] {
		t.Fatal(q)
	}
	found := false
	for _, v := range q {
		if v == (reviewPoint{4, 0}) {
			found = true
		}
	}
	if !found {
		t.Fatal("corner lost")
	}
	outline := inkOutline(q, 4)
	if len(outline) < 24 {
		t.Fatal("empty ink")
	}
	for _, v := range outline {
		if math.IsNaN(v.X) || math.IsNaN(v.Y) || math.IsInf(v.X, 0) || math.IsInf(v.Y, 0) {
			t.Fatal(v)
		}
	}
}
func TestV24GhostIsNotPersisted(t *testing.T) {
	m := mark{Kind: "line", Points: []reviewPoint{{0, 0}, {10, 10}}, Width: 2}
	g := m
	g.eraseGhost = true
	if !sameMarks([]mark{m}, []mark{g}) {
		t.Fatal("preview affects dirty state")
	}
}
