//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNetworkDeletePath(t *testing.T) {
	for _, tc := range []struct{
		path string
		kind uint32
		want bool
	}{
		{"C:\\Users\\test\\Downloads\\a.png", 3, false},
		{"T:\\folder\\a.png", 4, true},
		{"E:\\folder\\a.png", 4, true},
		{"\\\\server\\share\\a.png", 0, true},
		{"\\\\?\\UNC\\server\\share\\a.png", 0, true},
		{"\\\\?\\C:\\folder\\a.png", 3, false},
		{"X:\\folder\\a.png", 0, false},
	} {
		if got := isNetworkPath(tc.path, func(string) uint32 { return tc.kind }); got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.path, got, tc.want)
		}
	}
}

func TestNativeNetworkDelete(t *testing.T) {
	root := os.Getenv("PHOTO_TEST_NETWORK_ROOT")
	if root == "" {
		t.Skip("SMB fixture unavailable")
	}
	if !isNetworkDeletePath(filepath.Join(root, "frame.png")) {
		t.Fatal("SMB mapping not recognized")
	}
	p := filepath.Join(root, "plf-delete-fixture.png")
	if err := os.WriteFile(p, []byte("test image"), 0600); err != nil { t.Fatal(err) }
	defer os.Remove(p)
	if err := os.WriteFile(notesPath(p), []byte("{}"), 0600); err != nil { t.Fatal(err) }
	defer os.Remove(notesPath(p))
	st, err := os.Lstat(p)
	if err != nil { t.Fatal(err) }
	out := permanentDeletePair(p, st, deleteNetworkFile)
	if !out.imageGone || out.message != "" { t.Fatal(out) }
	for _, path := range []string{p, notesPath(p)} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) { t.Fatalf("%s remains: %v", path, err) }
	}
}
