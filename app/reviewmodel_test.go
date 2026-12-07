package main

import (
	"encoding/json"
	"math"
	"testing"
)

func TestReviewHistory(t *testing.T) {
	d := reviewDoc{Version: 1}
	a := mark{Kind: "arrow", Points: []reviewPoint{{0, 0}, {100, 0}}, Color: 0xff, Width: 4}
	d.add(a)
	d.add(mark{Kind: "pin", Points: []reviewPoint{{10, 10}}, Number: 1, FontSize: 20, Width: 4})
	if d.nextNumber() != 2 || len(d.Marks) != 2 {
		t.Fatal(d)
	}
	d.remove(0)
	if len(d.Marks) != 1 || !d.back() || len(d.Marks) != 2 || !d.forward() || len(d.Marks) != 1 {
		t.Fatal("history")
	}
	d.back()
	d.add(a)
	if d.forward() {
		t.Fatal("redo must be cleared")
	}
	b, e := json.Marshal(d)
	var loaded reviewDoc
	if e != nil || json.Unmarshal(b, &loaded) != nil || !validDoc(&loaded) || len(loaded.Marks) != 3 || loaded.dirty {
		t.Fatal("serialization")
	}
}
func TestReviewHit(t *testing.T) {
	a := mark{Kind: "arrow", Points: []reviewPoint{{0, 0}, {100, 0}}, Width: 4}
	if !hitMark(a, reviewPoint{50, 3}, 2) || hitMark(a, reviewPoint{50, 30}, 2) {
		t.Fatal("line hit")
	}
	a.Kind = "box"
	a.Points[1] = reviewPoint{100, 100}
	if !hitMark(a, reviewPoint{1, 50}, 2) || hitMark(a, reviewPoint{50, 50}, 2) {
		t.Fatal("box hit")
	}
	a.Kind = "ellipse"
	if !hitMark(a, reviewPoint{100, 50}, 2) || hitMark(a, reviewPoint{50, 50}, 2) {
		t.Fatal("ellipse hit")
	}
	a.Width = math.NaN()
	d := reviewDoc{Version: 1, Marks: []mark{a}}
	if validDoc(&d) {
		t.Fatal("nonfinite value accepted")
	}
}
func TestArrowHead(t *testing.T) {
	a, b := reviewPoint{0, 0}, reviewPoint{100, 0}
	c, d := arrowHead(a, b, 4)
	if c.X >= b.X || d.X != c.X || math.Abs(c.Y+d.Y) > 1e-8 {
		t.Fatal(c, d)
	}
}

func TestReviewV5(t *testing.T) {
	d := reviewDoc{Version: 1}
	m := mark{Kind: "pen", Points: []reviewPoint{{0, 0}, {20, 2}, {50, 10}}, Width: 4}
	d.add(m)
	a, ok := convertArrow(m)
	if !ok || a.Kind != "arrow" || len(a.Points) != 2 || a.Points[1] != m.Points[2] {
		t.Fatal(a)
	}
	d.replace(0, a)
	d.clear()
	if len(d.Marks) != 0 || !d.back() || d.Marks[0].Kind != "arrow" || !d.back() || d.Marks[0].Kind != "pen" {
		t.Fatal("clear or conversion undo")
	}
	seg := smoothSegments(m.Points)
	if len(seg) != 2 || seg[1].End != m.Points[2] || seg[0].End != m.Points[1] {
		t.Fatal(seg)
	}
	s := snapLine(reviewPoint{}, reviewPoint{100, 5})
	if math.Abs(s.Y) > 1e-9 {
		t.Fatal(s)
	}
}

func TestV6ResizeAndInk(t *testing.T) {
	m := mark{Kind: "box", Points: []reviewPoint{{10, 20}, {110, 70}}, Width: 4}
	v := resizeMark(m, 2, reviewPoint{210, 120}, false)
	if v.Points[0] != m.Points[0] || v.Points[1] != (reviewPoint{210, 120}) || m.Points[1] != (reviewPoint{110, 70}) {
		t.Fatal(v, m)
	}
	v = resizeMark(m, 0, reviewPoint{-90, -30}, true)
	if v.Points[1] != m.Points[1] || v.Points[0] != (reviewPoint{-90, -30}) {
		t.Fatal(v)
	}
	a := inkOutline([]reviewPoint{{0, 0}, {20, 1}, {40, 0}, {60, 20}}, 4)
	if len(a) < 24 {
		t.Fatal(len(a))
	}
	for _, p := range a {
		if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) {
			t.Fatal(p)
		}
	}
	if inkOutline([]reviewPoint{{0, 0}, {0, 0}}, 4) != nil {
		t.Fatal("degenerate")
	}
}

func TestV7MarqueeAndGroupUndo(t *testing.T) {
	d := reviewDoc{Version: 1}
	d.add(mark{Kind: "line", Points: []reviewPoint{{10, 10}, {30, 30}}, Width: 2})
	d.add(mark{Kind: "box", Points: []reviewPoint{{40, 40}, {60, 60}}, Width: 2})
	d.add(mark{Kind: "ellipse", Points: []reviewPoint{{80, 80}, {100, 100}}, Width: 2})
	selected := intersectedMarks(d.Marks, reviewPoint{70, 70}, reviewPoint{0, 0})
	if len(selected) != 2 || selected[0] != 0 || selected[1] != 1 {
		t.Fatal(selected)
	}
	moved := translateMarks(d.Marks, selected, 5, -3)
	if moved[0].Points[0] != (reviewPoint{15, 7}) || moved[1].Points[0] != (reviewPoint{45, 37}) || moved[2].Points[0] != d.Marks[2].Points[0] || d.Marks[0].Points[0] != (reviewPoint{10, 10}) {
		t.Fatal(moved)
	}
	d.change(moved)
	d.change(withoutMarks(d.Marks, selected))
	if len(d.Marks) != 1 || !d.back() || len(d.Marks) != 3 || !d.back() || d.Marks[0].Points[0] != (reviewPoint{10, 10}) {
		t.Fatal("group history")
	}
}
func TestV7InkCurveClosure(t *testing.T) {
	p := inkOutline([]reviewPoint{{0, 0}, {10, 0}, {15, 4}, {20, 20}, {60, 30}}, 5)
	a, segs := inkCurves(p)
	if len(segs) != len(p) || len(segs) == 0 || segs[len(segs)-1].End != a {
		t.Fatal("outline not closed")
	}
	for _, s := range segs {
		for _, q := range []reviewPoint{s.C1, s.C2, s.End} {
			if math.IsNaN(q.X) || math.IsNaN(q.Y) || math.IsInf(q.X, 0) || math.IsInf(q.Y, 0) {
				t.Fatal(q)
			}
		}
	}
}

func TestV8MarqueeTouch(t *testing.T) {
	marks := []mark{
		{Kind: "line", Points: []reviewPoint{{0, 0}, {100, 100}}, Width: 2},
		{Kind: "box", Points: []reviewPoint{{120, 120}, {220, 220}}, Width: 2},
		{Kind: "ellipse", Points: []reviewPoint{{240, 240}, {340, 340}}, Width: 2},
	}
	for _, c := range []struct {
		a, b reviewPoint
		want int
	}{{reviewPoint{40, 40}, reviewPoint{41, 41}, 0}, {reviewPoint{119, 130}, reviewPoint{120, 140}, 1}, {reviewPoint{290, 239}, reviewPoint{291, 240}, 2}, {reviewPoint{0, 80}, reviewPoint{5, 85}, -1}, {reviewPoint{150, 150}, reviewPoint{160, 160}, -1}, {reviewPoint{260, 260}, reviewPoint{261, 261}, -1}} {
		for _, ab := range [][2]reviewPoint{{c.a, c.b}, {c.b, c.a}} {
			v := intersectedMarks(marks, ab[0], ab[1])
			if c.want < 0 {
				if len(v) != 0 {
					t.Fatal(c, v)
				}
			} else if len(v) != 1 || v[0] != c.want {
				t.Fatal(c, v)
			}
		}
	}
}
func TestV8CurveAndTips(t *testing.T) {
	a := mark{Kind: "arrow", Points: []reviewPoint{{0, 0}, {100, 0}}, Width: 4}
	h := arrowHandles(a)
	if len(h) != 3 || h[1] != (reviewPoint{50, 0}) {
		t.Fatal(h)
	}
	h[1] = reviewPoint{50, 50}
	a.Points = h
	pts := arrowPath(a)
	if pts[0] != h[0] || pts[32] != h[1] || pts[64] != h[2] {
		t.Fatal(pts)
	}
	if !hitMark(a, h[1], 1) || hitMark(a, reviewPoint{50, 0}, 1) {
		t.Fatal("curve hit")
	}
	if v := intersectedMarks([]mark{a}, reviewPoint{49, 49}, reviewPoint{51, 51}); len(v) != 1 {
		t.Fatal("curve marquee", v)
	}
	for _, st := range tipStyles {
		for _, en := range tipStyles {
			m := a
			m.StartTip = st
			m.EndTip = en
			g := arrowTips(m)
			count := 0
			if st != "none" {
				count++
			}
			if en != "none" {
				count++
			}
			if len(g) != count {
				t.Fatal(st, en, g)
			}
			v := swapTips(m)
			if tipStyle(v, true) != en || tipStyle(v, false) != st || v.Points[1] != m.Points[1] {
				t.Fatal(v)
			}
		}
	}
	d := reviewDoc{Version: 1}
	d.add(a)
	m := swapTips(a)
	d.replace(0, m)
	if !d.back() || tipStyle(d.Marks[0], false) != "arrow" || !d.forward() || tipStyle(d.Marks[0], true) != "arrow" {
		t.Fatal("undo tip swap")
	}
	b, err := json.Marshal(d)
	var q reviewDoc
	if err != nil || json.Unmarshal(b, &q) != nil || !validDoc(&q) || len(q.Marks[0].Points) != 3 || tipStyle(q.Marks[0], true) != "arrow" {
		t.Fatal("roundtrip", string(b))
	}
	q.Marks[0].EndTip = "invalid"
	if validDoc(&q) {
		t.Fatal("invalid tip")
	}
}
