package main

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func rotationFormat(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png":
		return true
	}
	return false
}

func turnedSize(w, h, t int) (int, int) {
	if t&1 != 0 {
		return h, w
	}
	return w, h
}
func sourceXY(x, y, w, h, t int) (int, int) {
	switch t & 3 {
	case 1:
		return y, h - 1 - x
	case 2:
		return w - 1 - x, h - 1 - y
	case 3:
		return w - 1 - y, x
	}
	return x, y
}
func rotatedBytes(src []byte, w, h, t int) []byte {
	dw, dh := turnedSize(w, h, t)
	dst := make([]byte, len(src))
	parallelRange(dh, dw*dh, func(a, b int) {
		for y := a; y < b; y++ {
			for x := 0; x < dw; x++ {
				sx, sy := sourceXY(x, y, w, h, t)
				i, j := (sy*w+sx)*4, (y*dw+x)*4
				copy(dst[j:j+4], src[i:i+4])
			}
		}
	})
	return dst
}

type turnedPNG struct {
	image.Image
	turn int
}

func (p turnedPNG) Bounds() image.Rectangle {
	b := p.Image.Bounds()
	w, h := turnedSize(b.Dx(), b.Dy(), p.turn)
	return image.Rect(0, 0, w, h)
}
func (p turnedPNG) At(x, y int) color.Color {
	b := p.Image.Bounds()
	a, c := sourceXY(x, y, b.Dx(), b.Dy(), p.turn)
	return p.Image.At(a+b.Min.X, c+b.Min.Y)
}
func savePNGTurn(path string, out io.Writer, t int) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	var sig [8]byte
	if _, e = io.ReadFull(f, sig[:]); e != nil || string(sig[:]) != "\x89PNG\r\n\x1a\n" {
		return errors.New("not a PNG")
	}
	for {
		var chunk [8]byte
		if _, e = io.ReadFull(f, chunk[:]); e != nil {
			return e
		}
		name := string(chunk[4:])
		if name == "acTL" || name == "eXIf" || name == "iCCP" {
			return errors.New("animated, EXIF or ICC PNG: use Export instead")
		}
		if name == "IEND" {
			break
		}
		if _, e = f.Seek(int64(binary.BigEndian.Uint32(chunk[:4]))+4, io.SeekCurrent); e != nil {
			return e
		}
	}
	if _, e = f.Seek(0, 0); e != nil {
		return e
	}
	im, e := png.Decode(f)
	if e != nil {
		return e
	}
	return png.Encode(out, turnedPNG{im, t})
}
func replaceTurn(path string, original os.FileInfo, encode func(io.Writer) error) error {
	if original == nil || !original.Mode().IsRegular() {
		return errors.New("unable to verify original")
	}
	tmp, e := os.CreateTemp(filepath.Dir(path), ".photo-turn-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	e = encode(tmp)
	if e == nil {
		e = tmp.Sync()
	}
	ce := tmp.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	now, e := os.Lstat(path)
	if e != nil || !os.SameFile(original, now) || original.Size() != now.Size() || !original.ModTime().Equal(now.ModTime()) {
		return errors.New("original changed; reopen it first")
	}
	if _, e = os.Lstat(notesPath(path)); !os.IsNotExist(e) {
		return errors.New("review notes present; use Export instead")
	}
	return os.Rename(tmp.Name(), path)
}
