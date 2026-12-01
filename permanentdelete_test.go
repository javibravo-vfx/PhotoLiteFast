package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPermanentDeletePair(t *testing.T) {
	for _, tc := range []struct {
		name string
		side, failImage, pretend, failSide, replaced bool
		imageGone, noteGone bool
	}{
		{"image only", false, false, false, false, false, true, true},
		{"image and review", true, false, false, false, false, true, true},
		{"access denied", true, true, false, false, false, false, false},
		{"false success", true, false, true, false, false, false, false},
		{"review denied", true, false, false, true, false, true, false},
		{"replacement", true, false, false, false, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "frame.png")
			if err := os.WriteFile(p, []byte("frame"), 0600); err != nil { t.Fatal(err) }
			side := notesPath(p)
			if tc.side {
				if err := os.WriteFile(side, []byte("{}"), 0600); err != nil { t.Fatal(err) }
			}
			st, err := os.Lstat(p)
			if err != nil { t.Fatal(err) }
			if tc.replaced {
				if err := os.WriteFile(p, []byte("new frame"), 0600); err != nil { t.Fatal(err) }
			}
			var calls int
			out := permanentDeletePair(p, st, func(path string) error {
				calls++
				if path == p && tc.failImage || path == side && tc.failSide {
					return errors.New("access denied")
				}
				if tc.pretend { return nil }
				return os.Remove(path)
			})
			_, ie := os.Lstat(p)
			_, se := os.Lstat(side)
			if out.imageGone != tc.imageGone || os.IsNotExist(ie) != tc.imageGone || os.IsNotExist(se) != tc.noteGone {
				t.Fatalf("%+v, image=%v review=%v", out, ie, se)
			}
			if tc.replaced && calls != 0 || !tc.imageGone && calls > 1 {
				t.Fatalf("unsafe delete calls: %d", calls)
			}
			if (out.message != "") != (tc.failImage || tc.pretend || tc.failSide || tc.replaced) { t.Fatal(out) }
		})
	}
}

func TestPermanentDeleteNoIdentity(t *testing.T) {
	p := filepath.Join(t.TempDir(), "frame.png")
	if err := os.WriteFile(p, []byte("frame"), 0600); err != nil { t.Fatal(err) }
	out := permanentDeletePair(p, nil, func(string) error { t.Fatal("must not delete"); return nil })
	if out.imageGone || out.message == "" { t.Fatal(out) }
}
