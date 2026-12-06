package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func backupTestStage(t *testing.T, dest, name string, age int, extra string) string {
	t.Helper()
	stage := filepath.Join(dest, name)
	backup := filepath.Join(stage, "backup")
	if err := os.MkdirAll(filepath.Join(backup, "licenses"), 0700); err != nil { t.Fatal(err) }
	for _, rel := range []string{"PhotoLiteFast.exe", "README.txt", "OpenEXRCore_test.dll", "licenses/OpenEXR-LICENSE.md"} {
		if err := os.WriteFile(filepath.Join(backup, filepath.FromSlash(rel)), []byte("backup"), 0600); err != nil { t.Fatal(err) }
	}
	if extra != "" {
		if err := os.WriteFile(filepath.Join(stage, filepath.FromSlash(extra)), []byte("retain"), 0600); err != nil { t.Fatal(err) }
	}
	ts := time.Unix(int64(age), 0)
	if err := os.Chtimes(stage, ts, ts); err != nil { t.Fatal(err) }
	return stage
}

func assertBackupExists(t *testing.T, path string, want bool) {
	t.Helper()
	_, err := os.Lstat(path)
	if want && err != nil { t.Fatalf("expected %s to remain: %v", path, err) }
	if !want && !os.IsNotExist(err) { t.Fatalf("expected %s to be removed: %v", path, err) }
}

func TestPruneCompletedUpdateBackups(t *testing.T) {
	dest := t.TempDir()
	validate := func(string) error { return nil }
	if err := pruneCompletedUpdateBackups(dest, "", validate); err != nil { t.Fatal(err) }

	old := backupTestStage(t, dest, ".PhotoLiteFast-update-111", 100, "")
	newest := backupTestStage(t, dest, ".PhotoLiteFast-update-222", 200, "")
	incomplete := backupTestStage(t, dest, ".PhotoLiteFast-update-333", 300, "release.zip")
	active := backupTestStage(t, dest, ".PhotoLiteFast-update-444", 400, "update-helper.exe")
	unknown := backupTestStage(t, dest, ".PhotoLiteFast-update-555", 500, "backup/my-picture.png")
	unrelated := backupTestStage(t, dest, ".PhotoLiteFast-update-manual", 600, "")
	settings := filepath.Join(dest, "PhotoLiteFast.window.json")
	if err := os.WriteFile(settings, []byte("preferences"), 0600); err != nil { t.Fatal(err) }

	if err := pruneCompletedUpdateBackups(dest, "", validate); err != nil { t.Fatal(err) }
	assertBackupExists(t, old, false)
	for _, path := range []string{newest, incomplete, active, unknown, unrelated, settings} {
		assertBackupExists(t, path, true)
	}
	assertBackupExists(t, filepath.Join(unknown, "backup", "my-picture.png"), true)
	if data, err := os.ReadFile(settings); err != nil || string(data) != "preferences" {
		t.Fatal("preferences modified", err)
	}
	// More launches must be idempotent.
	if err := pruneCompletedUpdateBackups(dest, "", validate); err != nil { t.Fatal(err) }
	assertBackupExists(t, newest, true)
}

func TestPruneKeepsRestartedStageAndRejectsRedirects(t *testing.T) {
	dest := t.TempDir()
	old := backupTestStage(t, dest, ".PhotoLiteFast-update-101", 100, "")
	restarted := backupTestStage(t, dest, ".PhotoLiteFast-update-102", 200, "")
	newest := backupTestStage(t, dest, ".PhotoLiteFast-update-103", 300, "")
	redirected := backupTestStage(t, dest, ".PhotoLiteFast-update-104", 50, "")
	validate := func(path string) error {
		if path == filepath.Join(redirected, "backup", "licenses") { return errors.New("reparse point") }
		return nil
	}
	if err := pruneCompletedUpdateBackups(dest, filepath.Base(restarted), validate); err != nil { t.Fatal(err) }
	assertBackupExists(t, old, false)
	for _, path := range []string{restarted, newest, redirected} { assertBackupExists(t, path, true) }
	// The next launch retains just the latest eligible backup.
	if err := pruneCompletedUpdateBackups(dest, "", validate); err != nil { t.Fatal(err) }
	assertBackupExists(t, restarted, false)
	assertBackupExists(t, newest, true)
	assertBackupExists(t, redirected, true)
}

func TestPruneRetainsIncompleteBackupAndNoRecursiveDeletion(t *testing.T) {
	dest := t.TempDir()
	old := backupTestStage(t, dest, ".PhotoLiteFast-update-201", 100, "")
	newest := backupTestStage(t, dest, ".PhotoLiteFast-update-202", 200, "")
	partial := backupTestStage(t, dest, ".PhotoLiteFast-update-203", 300, "")
	if err := os.Remove(filepath.Join(partial, "backup", "PhotoLiteFast.exe")); err != nil { t.Fatal(err) }
	// An arbitrary directory under a backup must disqualify that stage.
	if err := os.Mkdir(filepath.Join(old, "backup", "personal"), 0700); err != nil { t.Fatal(err) }
	if err := pruneCompletedUpdateBackups(dest, "", func(string) error { return nil }); err != nil { t.Fatal(err) }
	for _, path := range []string{old, newest, partial} { assertBackupExists(t, path, true) }
}
