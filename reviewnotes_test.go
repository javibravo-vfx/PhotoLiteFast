package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveClearReviewRemovesSidecar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shot.png")
	if e := os.WriteFile(path, []byte("original"), 0600); e != nil {
		t.Fatal(e)
	}
	d := &reviewDoc{Version: 1}
	d.add(mark{Kind: "line", Points: []reviewPoint{{1, 2}, {3, 4}}, Width: 4})
	if e := writeNotes(path, d); e != nil || d.dirty {
		t.Fatal(e, d.dirty)
	}
	b, e := os.ReadFile(notesPath(path))
	var saved reviewDoc
	if e != nil || json.Unmarshal(b, &saved) != nil || len(saved.Marks) != 1 {
		t.Fatal("missing review", e)
	}
	d.clear()
	if _, e = os.Stat(notesPath(path)); e != nil {
		t.Fatal("clear without save must retain sidecar", e)
	}
	if e = writeNotes(path, d); e != nil || d.dirty {
		t.Fatal(e, d.dirty)
	}
	if _, e = os.Stat(notesPath(path)); !os.IsNotExist(e) {
		t.Fatal("sidecar still present", e)
	}
	if b, e = os.ReadFile(path); e != nil || string(b) != "original" {
		t.Fatal("original touched", e)
	}
	if !d.back() {
		t.Fatal("clear should remain undoable after save")
	}
	if e = writeNotes(path, d); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(notesPath(path)); e != nil {
		t.Fatal("undo must restore sidecar on save", e)
	}
	if !d.forward() {
		t.Fatal("redo failed")
	}
	if e = writeNotes(path, d); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(notesPath(path)); !os.IsNotExist(e) {
		t.Fatal("redo did not remove", e)
	}
}
func TestSaveEmptyReviewNoSidecar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frame.png")
	d := &reviewDoc{Version: 1, dirty: true}
	if e := writeNotes(path, d); e != nil || d.dirty {
		t.Fatal(e, d.dirty)
	}
	if _, e := os.Stat(notesPath(path)); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
func TestSaveLegacyEmptyReview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frame.png")
	if e := os.WriteFile(notesPath(path), []byte(`{"version":1,"marks":[]}`), 0600); e != nil {
		t.Fatal(e)
	}
	d := &reviewDoc{Version: 1, emptySidecar: true}
	if e := writeNotes(path, d); e != nil || d.emptySidecar {
		t.Fatal(e, d.emptySidecar)
	}
	if _, e := os.Stat(notesPath(path)); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
func TestSaveEmptyReviewFailureRetainsDirty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frame.png")
	if e := os.Mkdir(notesPath(path), 0700); e != nil {
		t.Fatal(e)
	}
	d := &reviewDoc{Version: 1, dirty: true}
	if e := writeNotes(path, d); e == nil || !d.dirty {
		t.Fatal("failed deletion must remain dirty", e)
	}
	if st, e := os.Stat(notesPath(path)); e != nil || !st.IsDir() {
		t.Fatal("directory must be preserved", e)
	}
}
