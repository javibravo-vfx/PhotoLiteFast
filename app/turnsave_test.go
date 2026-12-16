package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestTurnRasterOrder(t *testing.T) {
	src := make([]byte, 24)
	for i := 0; i < 6; i++ {
		src[i*4] = byte(i + 1)
	}
	for turn, want := range [][]byte{{1, 2, 3, 4, 5, 6}, {4, 1, 5, 2, 6, 3}, {6, 5, 4, 3, 2, 1}, {3, 6, 2, 5, 1, 4}} {
		got := rotatedBytes(src, 3, 2, turn)
		for i, v := range want {
			if got[4*i] != v {
				t.Fatal(turn, i, got)
			}
		}
	}
}
func TestTurnOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.png")
	im := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	im.SetNRGBA(0, 0, color.NRGBA{123, 45, 89, 128})
	var buf bytes.Buffer
	if e := png.Encode(&buf, im); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, buf.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	info, _ := os.Lstat(path)
	encode := func(w io.Writer) error { return savePNGTurn(path, w, 1) }
	check := func() {
		b, e := os.ReadFile(path)
		if e != nil || !bytes.Equal(b, buf.Bytes()) {
			t.Fatal("original damaged")
		}
	}
	if replaceTurn(path, info, func(w io.Writer) error { w.Write([]byte("broken")); return errors.New("failed") }) == nil {
		t.Fatal("write failure ignored")
	}
	check()
	if e := os.WriteFile(notesPath(path), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	if replaceTurn(path, info, encode) == nil {
		t.Fatal("notes ignored")
	}
	check()
	os.Remove(notesPath(path))
	if e := replaceTurn(path, info, encode); e != nil {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(path)
	pic, e := png.Decode(bytes.NewReader(got))
	if e != nil || pic.Bounds() != image.Rect(0, 0, 2, 3) || pic.At(1, 0) != im.At(0, 0) {
		t.Fatal("incorrect PNG turn", e)
	}
	if replaceTurn(path, info, encode) == nil {
		t.Fatal("stale overwrite")
	}
}
