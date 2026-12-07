package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

// MkdirTemp appends a decimal random suffix. Restrict cleanup to those exact
// updater-owned sibling directories, never arbitrary similarly named folders.
var updateStagePattern = regexp.MustCompile(`^\.PhotoLiteFast-update-[0-9]+$`)

type completedUpdateBackup struct {
	name string
	modified time.Time
	files []string
	licenses bool
}

// The previous updater deletes release.zip, new, verified and the helper only
// after a successful install/restart. A stage containing ONLY backup/ is the
// legacy completed-update layout. Any incomplete, unfamiliar or redirected
// stage is deliberately left alone for manual recovery.
func inspectCompletedUpdateBackup(dest, name string, validate func(string) error) (completedUpdateBackup, bool) {
	var result completedUpdateBackup
	if !updateStagePattern.MatchString(name) { return result, false }
	stage := filepath.Join(dest, name)
	backup := filepath.Join(stage, "backup")
	for _, path := range []string{dest, stage, backup} {
		if validate(path) != nil { return result, false }
		st, err := os.Lstat(path)
		if err != nil || !st.IsDir() { return result, false }
	}
	info, err := os.Lstat(stage)
	if err != nil { return result, false }
	entries, err := os.ReadDir(stage)
	if err != nil || len(entries) != 1 || entries[0].Name() != "backup" || !entries[0].IsDir() {
		return result, false
	}
	result.name, result.modified = name, info.ModTime()
	hasExecutable := false
	err = filepath.WalkDir(backup, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil { return walkErr }
		if err := validate(path); err != nil { return err }
		rel, err := filepath.Rel(backup, path)
		if err != nil { return err }
		rel = filepath.ToSlash(rel)
		if rel == "." { return nil }
		if d.IsDir() {
			if rel != "licenses" { return errors.New("unexpected backup directory") }
			result.licenses = true
			return nil
		}
		info, err := d.Info()
		if err != nil { return err }
		if _, ok := updatePackagePath("PhotoLiteFast/" + rel); !ok || !info.Mode().IsRegular() {
			return errors.New("unexpected backup file")
		}
		if rel == "PhotoLiteFast.exe" { hasExecutable = true }
		result.files = append(result.files, rel)
		return nil
	})
	if err != nil || !hasExecutable { return completedUpdateBackup{}, false }
	return result, true
}

// Remove only individually validated, allowlisted files. Do not use RemoveAll:
// even if a directory changes after inspection, unrelated contents must not
// be deleted. Remove the old EXE last so a partially cleaned stage is retryable.
func removeCompletedUpdateBackup(dest, name string, validate func(string) error) error {
	b, ok := inspectCompletedUpdateBackup(dest, name, validate)
	if !ok { return nil }
	stage := filepath.Join(dest, name)
	backup := filepath.Join(stage, "backup")
	remove := func(path string, dir bool) error {
		for _, p := range []string{dest, stage, backup, filepath.Dir(path), path} {
			if err := validate(p); err != nil { return err }
		}
		st, err := os.Lstat(path)
		if os.IsNotExist(err) { return nil }
		if err != nil { return err }
		if (dir && !st.IsDir()) || (!dir && !st.Mode().IsRegular()) {
			return errors.New("backup entry changed during cleanup")
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) { return err }
		return nil
	}
	for _, rel := range b.files {
		if rel == "PhotoLiteFast.exe" { continue }
		if err := remove(filepath.Join(backup, filepath.FromSlash(rel)), false); err != nil { return err }
	}
	if b.licenses {
		if err := remove(filepath.Join(backup, "licenses"), true); err != nil { return err }
	}
	if err := remove(filepath.Join(backup, "PhotoLiteFast.exe"), false); err != nil { return err }
	if err := remove(backup, true); err != nil { return err }
	return remove(stage, true)
}

// Retain the newest completed backup, plus the just-restarted stage if a
// concurrent updater completed another one. The next normal launch prunes
// that rare extra backup. Never prune partial/failed updates.
func pruneCompletedUpdateBackups(dest, keepStage string, validate func(string) error) error {
	if err := validate(dest); err != nil { return err }
	entries, err := os.ReadDir(dest)
	if err != nil { return err }
	var backups []completedUpdateBackup
	for _, entry := range entries {
		if !entry.IsDir() || !updateStagePattern.MatchString(entry.Name()) { continue }
		if b, ok := inspectCompletedUpdateBackup(dest, entry.Name(), validate); ok {
			backups = append(backups, b)
		}
	}
	sort.Slice(backups, func(i, j int) bool {
		if backups[i].modified.Equal(backups[j].modified) { return backups[i].name > backups[j].name }
		return backups[i].modified.After(backups[j].modified)
	})
	if len(backups) < 2 { return nil }
	var failures []error
	for _, b := range backups[1:] {
		if b.name == keepStage { continue }
		if err := removeCompletedUpdateBackup(dest, b.name, validate); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", b.name, err))
		}
	}
	return errors.Join(failures...)
}
