package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReviewVisibilityDefaultAndNavigation(t *testing.T) {
	v := newReviewVisibility()
	v.open()
	d := &reviewDoc{Marks: []mark{{Kind: "pen"}}}
	if !v.auto || !v.visible(false, d) || v.visible(false, nil) || v.visible(false, &reviewDoc{}) {
		t.Fatal("default overlay")
	}
	g := v.generation
	v.hide()
	if v.visible(false, d) || v.accepts(g) {
		t.Fatal("hide or stale result")
	}
	v.open()
	if !v.visible(false, d) || !v.accepts(v.generation) {
		t.Fatal("next image")
	}
	v.toggleAuto()
	if v.auto || v.visible(false, d) {
		t.Fatal("disable auto")
	}
	v.toggle()
	if !v.visible(false, d) {
		t.Fatal("manual show")
	}
	v.open()
	if v.visible(false, d) || !v.visible(true, nil) {
		t.Fatal("manual editor or next image")
	}
}
func TestReadNotesMissingEmptyAndValid(t *testing.T) {
	p := filepath.Join(t.TempDir(), "shot.png")
	d, e := readNotes(p)
	if e != nil || d != nil {
		t.Fatal(d, e)
	}
	if e = os.WriteFile(notesPath(p), []byte(`{"version":1,"marks":[]}`), 0600); e != nil {
		t.Fatal(e)
	}
	d, e = readNotes(p)
	if e != nil || d == nil || !d.emptySidecar || len(d.Marks) != 0 {
		t.Fatal(d, e)
	}
	d = &reviewDoc{Version: 1, Marks: []mark{{Kind: "pen", Points: []reviewPoint{{1, 2}, {3, 4}}, Color: 255, Width: 4}}}
	if e = writeNotes(p, d); e != nil {
		t.Fatal(e)
	}
	d, e = readNotes(p)
	if e != nil || len(d.Marks) != 1 || len(d.Marks[0].ink) == 0 {
		t.Fatal(d, e)
	}
}
func TestReadNotesRejectInvalid(t *testing.T) {
	p := filepath.Join(t.TempDir(), "shot.png")
	for _, s := range []string{`{`, `{"version":2,"marks":[]}`, `{"version":1,"marks":[{"kind":"bad"}]}`} {
		if e := os.WriteFile(notesPath(p), []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
		if d, e := readNotes(p); d != nil || e == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
