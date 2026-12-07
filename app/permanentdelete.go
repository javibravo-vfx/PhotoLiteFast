package main

import "os"

// Called only after explicit user confirmation of a network delete. Preserve
// the original file identity and review-sidecar safeguards used by recyclePair.
func permanentDeletePair(path string, expected os.FileInfo, remove func(string) error) recycleOutcome {
	st, err := os.Lstat(path)
	if err != nil || expected == nil || !st.Mode().IsRegular() || !unchangedFile(path, expected) {
		return recycleOutcome{false, "Could not delete image — file unavailable or changed"}
	}
	side := notesPath(path)
	note, err := os.Lstat(side)
	if err != nil && !os.IsNotExist(err) || err == nil && !note.Mode().IsRegular() {
		return recycleOutcome{false, "Could not access review JSON — image kept"}
	}
	if !unchangedFile(path, st) {
		return recycleOutcome{false, "Image changed — delete cancelled"}
	}
	if err := remove(path); err != nil {
		return recycleOutcome{false, "Could not delete image — " + err.Error()}
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return recycleOutcome{false, "Could not verify deletion of image — review kept"}
	}
	if note == nil {
		if _, err := os.Lstat(side); !os.IsNotExist(err) {
			return recycleOutcome{true, "Image deleted — new or inaccessible review JSON kept"}
		}
		return recycleOutcome{true, ""}
	}
	if _, err := os.Lstat(side); os.IsNotExist(err) {
		return recycleOutcome{true, ""}
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return recycleOutcome{false, "Image was replaced — review kept"}
	}
	if !unchangedFile(side, note) {
		return recycleOutcome{true, "Image deleted — review JSON changed or unavailable; kept"}
	}
	if err := remove(side); err != nil {
		return recycleOutcome{true, "Image deleted — could not delete review JSON: " + err.Error()}
	}
	if _, err := os.Lstat(side); !os.IsNotExist(err) {
		return recycleOutcome{true, "Image deleted — could not verify review JSON deletion"}
	}
	return recycleOutcome{true, ""}
}
