package main

import "os"

type recycleOutcome struct {
	imageGone bool
	message   string
}

func unchangedFile(path string, old os.FileInfo) bool {
	now, err := os.Lstat(path)
	return err == nil && old != nil && now.Mode().IsRegular() && os.SameFile(old, now) && old.Size() == now.Size() && old.ModTime().Equal(now.ModTime())
}

// Recycle the image first, then its exact review sidecar. A failed image
// operation must not delete the review. Never remove permanently as a fallback.
func recyclePair(path string, expected os.FileInfo, recycle func(string) bool) recycleOutcome {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || (expected != nil && !unchangedFile(path, expected)) {
		return recycleOutcome{os.IsNotExist(err), "Could not recycle image — file missing or changed"}
	}
	side := notesPath(path)
	note, err := os.Lstat(side)
	if err != nil && !os.IsNotExist(err) || err == nil && !note.Mode().IsRegular() {
		return recycleOutcome{false, "Could not access review JSON — image kept"}
	}
	if !unchangedFile(path, st) || !recycle(path) {
		_, e := os.Lstat(path)
		return recycleOutcome{os.IsNotExist(e), "Could not confirm recycling image — review kept"}
	}
	if _, e := os.Lstat(path); !os.IsNotExist(e) {
		return recycleOutcome{false, "Image still exists — review kept"}
	}
	if note == nil {
		// A review may have been created externally during the image operation.
		if _, e := os.Lstat(side); !os.IsNotExist(e) {
			return recycleOutcome{true, "Image recycled — new or inaccessible review JSON kept"}
		}
		return recycleOutcome{true, ""}
	}
	if _, e := os.Lstat(side); os.IsNotExist(e) {
		return recycleOutcome{true, ""}
	}
	if _, e := os.Lstat(path); !os.IsNotExist(e) {
		return recycleOutcome{false, "Image was replaced — review kept"}
	}
	if !unchangedFile(side, note) || !recycle(side) {
		return recycleOutcome{true, "Image recycled — could not recycle review JSON"}
	}
	if _, e := os.Lstat(side); !os.IsNotExist(e) {
		return recycleOutcome{true, "Image recycled — review JSON still exists"}
	}
	return recycleOutcome{true, ""}
}
