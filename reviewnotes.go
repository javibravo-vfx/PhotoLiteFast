package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func notesPath(path string) string { return path + ".review.json" }

// readNotes is safe to run off the UI thread. Absence is not an error.
func readNotes(path string) (*reviewDoc, error) {
	f, e := os.Open(notesPath(path))
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	const limit = 12 << 20
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, fmt.Errorf("invalid review file")
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil {
		return nil, e
	}
	var d reviewDoc
	if len(b) > limit || json.Unmarshal(b, &d) != nil || !validDoc(&d) {
		return nil, fmt.Errorf("invalid review notes")
	}
	d.emptySidecar = len(d.Marks) == 0
	d.rememberSaved()
	for i := range d.Marks {
		prepareInk(&d.Marks[i])
	}
	return &d, nil
}

func writeNotes(path string, d *reviewDoc) error {
	// An empty review is represented by the absence of its sidecar.
	name := notesPath(path)
	if len(d.Marks) == 0 {
		st, e := os.Lstat(name)
		if e == nil {
			if !st.Mode().IsRegular() {
				return fmt.Errorf("review sidecar is not a regular file: %s", name)
			}
			e = os.Remove(name)
		}
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		d.rememberSaved()
		d.emptySidecar = false
		return nil
	}
	b, e := json.MarshalIndent(d, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(name), ".review-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(tmp, name); e != nil {
		return e
	}
	d.rememberSaved()
	d.emptySidecar = false
	return nil
}
