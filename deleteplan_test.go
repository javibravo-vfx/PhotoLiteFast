package main

import (
	"reflect"
	"testing"
)

func TestAfterDelete(t *testing.T) {
	for _, c := range []struct {
		path string
		want []string
		idx  int
	}{{"a", []string{"b", "c"}, 0}, {"B", []string{"a", "c"}, 1}, {"c", []string{"a", "b"}, 1}, {"z", []string{"a", "b", "c"}, -1}} {
		got, i := afterDelete([]string{"a", "b", "c"}, c.path)
		if !reflect.DeepEqual(got, c.want) || i != c.idx {
			t.Fatalf("%s: %v %d", c.path, got, i)
		}
	}
	got, i := afterDelete([]string{"a"}, "a")
	if len(got) != 0 || i != -1 {
		t.Fatal(got, i)
	}
}

func TestAvailableDeleteIndex(t *testing.T) {
	paths := []string{"a.png", "b.png", "c.png"}
	if got := availableDeleteIndex(paths, 1, map[string]bool{"b.png": true}); got != 2 {
		t.Fatal(got)
	}
	if got := availableDeleteIndex(paths, 1, map[string]bool{"b.png": true, "c.png": true}); got != 0 {
		t.Fatal(got)
	}
	if got := availableDeleteIndex(paths, 1, map[string]bool{"a.png": true, "b.png": true, "c.png": true}); got != -1 {
		t.Fatal(got)
	}
}
