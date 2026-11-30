package main

import (
	"os"
	"path/filepath"
	"testing"
)

func dirtyTestMark() mark {
	return mark{Kind: "pen", Points: []reviewPoint{{1, 2}, {3, 4}}, Width: 4, Color: 255}
}
func TestNewReviewClearIsClean(t *testing.T) {
	d := &reviewDoc{Version: 1}
	d.add(dirtyTestMark())
	d.add(mark{Kind: "text", Points: []reviewPoint{{4, 5}}, Width: 4, FontSize: 20, Text: "Fix"})
	if !d.dirty {
		t.Fatal("new marks should be dirty")
	}
	d.clear()
	if d.dirty {
		t.Fatal("new empty review should be clean")
	}
	if !d.back() || !d.dirty {
		t.Fatal("undo clear restores unsaved changes")
	}
	if !d.forward() || d.dirty {
		t.Fatal("redo clear restores clean state")
	}
}
func TestLastMarkRemovedOrUndoneIsClean(t *testing.T) {
	d := &reviewDoc{Version: 1}
	d.add(dirtyTestMark())
	d.remove(0)
	if d.dirty {
		t.Fatal("delete last mark should be clean")
	}
	d.add(dirtyTestMark())
	if !d.back() || d.dirty {
		t.Fatal("undo to empty should be clean")
	}
}
func TestSavedReviewDirtyBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shot.png")
	d := &reviewDoc{Version: 1}
	d.add(dirtyTestMark())
	if err := writeNotes(path, d); err != nil {
		t.Fatal(err)
	}
	d, err := readNotes(path)
	if err != nil || d == nil {
		t.Fatal(err)
	}
	if d.dirty {
		t.Fatal("loaded review dirty")
	}
	d.clear()
	if !d.dirty {
		t.Fatal("clearing existing review must prompt")
	}
	if !d.back() || d.dirty {
		t.Fatal("undo to saved content should be clean")
	}
	if !d.forward() || !d.dirty {
		t.Fatal("redo clear should be dirty")
	}
	if err := writeNotes(path, d); err != nil || d.dirty {
		t.Fatal(err, d.dirty)
	}
	if _, err := os.Stat(notesPath(path)); !os.IsNotExist(err) {
		t.Fatal("sidecar remains", err)
	}
	if !d.back() || !d.dirty {
		t.Fatal("undo after saving deletion restores unsaved marks")
	}
	if !d.forward() || d.dirty {
		t.Fatal("redo returns to saved empty state")
	}
}
func TestSavedReviewEditRevert(t *testing.T) {
	d := &reviewDoc{Version: 1}
	d.add(dirtyTestMark())
	d.rememberSaved()
	m := d.Marks[0]
	m.Color = 123
	d.replace(0, m)
	if !d.dirty {
		t.Fatal("modified color should be dirty")
	}
	m.Color = 255
	d.replace(0, m)
	if d.dirty {
		t.Fatal("reverting color should be clean")
	}
	m.Points = append([]reviewPoint(nil), m.Points...)
	m.Points[0].X++
	d.replace(0, m)
	if !d.dirty {
		t.Fatal("changed geometry should be dirty")
	}
	if !d.back() || d.dirty {
		t.Fatal("undo geometry should be clean")
	}
}
func TestLegacyEmptyReviewNoPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shot.png")
	if err := os.WriteFile(notesPath(path), []byte(`{"version":1,"marks":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := readNotes(path)
	if err != nil || d == nil {
		t.Fatal(err)
	}
	d.add(dirtyTestMark())
	d.clear()
	if d.dirty || !d.emptySidecar {
		t.Fatal("legacy empty review should remain clean and explicitly removable")
	}
	if err := writeNotes(path, d); err != nil || d.emptySidecar {
		t.Fatal(err)
	}
}
