package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRecyclePair(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		side, failImage, failSide bool
		gone, noteGone            bool
		calls                     int
	}{
		{"image only", false, false, false, true, true, 1},
		{"image with review", true, false, false, true, true, 2},
		{"image refused", true, true, false, false, false, 1},
		{"review refused", true, false, true, true, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "frame.png")
			if e := os.WriteFile(p, []byte("image"), 0600); e != nil {
				t.Fatal(e)
			}
			if tc.side {
				if e := os.WriteFile(notesPath(p), []byte("{}"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			st, _ := os.Lstat(p)
			var calls []string
			result := recyclePair(p, st, func(path string) bool {
				calls = append(calls, path)
				if path == p && tc.failImage || path == notesPath(p) && tc.failSide {
					return false
				}
				return os.Remove(path) == nil // fake recycler for unit test only
			})
			_, imErr := os.Lstat(p)
			_, noteErr := os.Lstat(notesPath(p))
			if result.imageGone != tc.gone || os.IsNotExist(imErr) != tc.gone || os.IsNotExist(noteErr) != tc.noteGone || len(calls) != tc.calls || calls[0] != p {
				t.Fatalf("%+v calls=%v errors=%v %v", result, calls, imErr, noteErr)
			}
			if (result.message != "") != (tc.failImage || tc.failSide) {
				t.Fatal(result)
			}
			if len(calls) == 2 && calls[1] != notesPath(p) {
				t.Fatal(calls)
			}
		})
	}
}
func TestRecycleRejectsChangedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "frame.png")
	os.WriteFile(p, []byte("first"), 0600)
	st, _ := os.Lstat(p)
	os.WriteFile(p, []byte("replacement"), 0600)
	r := recyclePair(p, st, func(string) bool { t.Fatal("must not recycle changed file"); return false })
	if r.imageGone || r.message == "" {
		t.Fatal(r)
	}
}
func TestRecycleRejectsDirectorySidecar(t *testing.T) {
	p := filepath.Join(t.TempDir(), "frame.png")
	os.WriteFile(p, []byte("image"), 0600)
	os.Mkdir(notesPath(p), 0700)
	r := recyclePair(p, nil, func(string) bool { t.Fatal("must not recycle if review is a directory"); return false })
	if r.imageGone || r.message == "" {
		t.Fatal(r)
	}
}
func TestRecycleChangedSidecar(t *testing.T) {
	p := filepath.Join(t.TempDir(), "frame.png")
	os.WriteFile(p, []byte("image"), 0600)
	os.WriteFile(notesPath(p), []byte("{}"), 0600)
	r := recyclePair(p, nil, func(path string) bool {
		if path != p {
			t.Fatal("must not recycle replacement review")
		}
		os.WriteFile(notesPath(p), []byte("updated"), 0600)
		return os.Remove(path) == nil
	})
	if !r.imageGone || r.message == "" {
		t.Fatal(r)
	}
}
func TestFilterDeletedPaths(t *testing.T) {
	got := filterDeletedPaths([]string{"A.png", "B.png", "C.png"}, map[string]bool{"a.png": true}, map[string]bool{"c.png": true})
	if !reflect.DeepEqual(got, []string{"B.png"}) {
		t.Fatal(got)
	}
}
func TestConsecutiveDelete(t *testing.T) {
	a, i := afterDelete([]string{"a", "b", "c", "d"}, "b")
	if a[i] != "c" {
		t.Fatal(a, i)
	}
	a, i = afterDelete(a, a[i])
	if a[i] != "d" {
		t.Fatal(a, i)
	}
	a, i = afterDelete(a, a[i])
	if a[i] != "a" {
		t.Fatal(a, i)
	}
	a, i = afterDelete(a, a[i])
	if i != -1 || len(a) != 0 {
		t.Fatal(a, i)
	}
}
