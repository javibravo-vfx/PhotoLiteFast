package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Display-referred formats Windows has no built-in WIC codec for.
// They decode to straight-alpha NRGBA; scaledBGRA produces the same
// premultiplied BGRA layout the WIC path delivers.

func isOwnSDR(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tga", ".psd", ".psb":
		return true
	}
	return false
}

func decodeOwnSDRFile(path string) (*image.NRGBA, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tga":
		b, e := os.ReadFile(path)
		if e != nil {
			return nil, e
		}
		return decodeTGA(b)
	case ".psd", ".psb":
		f, e := os.Open(path)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		return decodePSDComposite(bufio.NewReaderSize(f, 1<<20))
	}
	return nil, errors.New("unsupported format")
}

// scaledBGRA area-averages (in premultiplied space) to w x h.
func scaledBGRA(src *image.NRGBA, w, h int) []byte {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	out := make([]byte, w*h*4)
	if sw == w && sh == h {
		parallelRange(h, w*h, func(a, b int) {
			for y := a; y < b; y++ {
				for x := 0; x < w; x++ {
					s := src.Pix[y*src.Stride+x*4:]
					al := uint32(s[3])
					i := (y*w + x) * 4
					out[i] = byte((uint32(s[2])*al + 127) / 255)
					out[i+1] = byte((uint32(s[1])*al + 127) / 255)
					out[i+2] = byte((uint32(s[0])*al + 127) / 255)
					out[i+3] = s[3]
				}
			}
		})
		return out
	}
	parallelRange(h, sw*sh, func(a, b int) {
		for y := a; y < b; y++ {
			y0, y1 := y*sh/h, max(y*sh/h+1, (y+1)*sh/h)
			for x := 0; x < w; x++ {
				x0, x1 := x*sw/w, max(x*sw/w+1, (x+1)*sw/w)
				var r, g, bl, al, n uint64
				for yy := y0; yy < y1; yy++ {
					row := src.Pix[yy*src.Stride:]
					for xx := x0; xx < x1; xx++ {
						s := row[xx*4:]
						a := uint64(s[3])
						r += uint64(s[0]) * a
						g += uint64(s[1]) * a
						bl += uint64(s[2]) * a
						al += a
						n++
					}
				}
				i := (y*w + x) * 4
				d := n * 255
				out[i] = byte((bl + d/2) / d)
				out[i+1] = byte((g + d/2) / d)
				out[i+2] = byte((r + d/2) / d)
				out[i+3] = byte((al + n/2) / n)
			}
		}
	})
	return out
}

// ---------------------------------------------------------------- TGA

func decodeTGA(b []byte) (*image.NRGBA, error) {
	if len(b) < 18 {
		return nil, errors.New("truncated TGA header")
	}
	idLen, cmapType, kind := int(b[0]), int(b[1]), int(b[2])
	cmapFirst, cmapLen, cmapBits := int(binary.LittleEndian.Uint16(b[3:])), int(binary.LittleEndian.Uint16(b[5:])), int(b[7])
	w, h := int(binary.LittleEndian.Uint16(b[12:])), int(binary.LittleEndian.Uint16(b[14:]))
	depth, desc := int(b[16]), int(b[17])
	if w == 0 || h == 0 || int64(w)*int64(h) > maxSDRPixels {
		return nil, errors.New("invalid TGA dimensions")
	}
	rle := kind >= 9
	base := kind
	if rle {
		base -= 8
	}
	if base != 1 && base != 2 && base != 3 {
		return nil, fmt.Errorf("unsupported TGA image type %d", kind)
	}
	p := 18 + idLen
	var palette [][4]byte
	if cmapType == 1 {
		eb := (cmapBits + 7) / 8
		if eb < 2 || eb > 4 || p+cmapLen*eb > len(b) {
			return nil, errors.New("invalid TGA color map")
		}
		palette = make([][4]byte, cmapFirst+cmapLen)
		for i := 0; i < cmapLen; i++ {
			palette[cmapFirst+i] = tgaColor(b[p+i*eb:], cmapBits, true)
		}
		p += cmapLen * eb
	}
	if base == 1 && (palette == nil || depth != 8 && depth != 16) {
		return nil, errors.New("invalid color-mapped TGA")
	}
	if base == 2 && depth != 15 && depth != 16 && depth != 24 && depth != 32 {
		return nil, fmt.Errorf("unsupported TGA depth %d", depth)
	}
	if base == 3 && depth != 8 && depth != 16 {
		return nil, fmt.Errorf("unsupported grayscale TGA depth %d", depth)
	}
	pb := (depth + 7) / 8
	n := w * h
	raw := make([]byte, n*pb)
	if !rle {
		if p+len(raw) > len(b) {
			return nil, errors.New("truncated TGA pixel data")
		}
		copy(raw, b[p:])
	} else {
		for o := 0; o < len(raw); {
			if p >= len(b) {
				return nil, errors.New("truncated TGA RLE data")
			}
			c := int(b[p])
			p++
			cnt := (c & 0x7f) + 1
			if o+cnt*pb > len(raw) {
				cnt = (len(raw) - o) / pb
			}
			if c&0x80 != 0 {
				if p+pb > len(b) {
					return nil, errors.New("truncated TGA RLE data")
				}
				for j := 0; j < cnt; j++ {
					copy(raw[o+j*pb:], b[p:p+pb])
				}
				p += pb
			} else {
				if p+cnt*pb > len(b) {
					return nil, errors.New("truncated TGA RLE data")
				}
				copy(raw[o:], b[p:p+cnt*pb])
				p += cnt * pb
			}
			o += cnt * pb
		}
	}
	alphaBits := desc & 0x0f
	useAlpha := (depth == 32 && alphaBits >= 8) || (base == 2 && depth == 16 && alphaBits == 1) || (base == 3 && depth == 16)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	rightToLeft, topToBottom := desc&0x10 != 0, desc&0x20 != 0
	anyAlpha := false
	for y := 0; y < h; y++ {
		dy := h - 1 - y
		if topToBottom {
			dy = y
		}
		for x := 0; x < w; x++ {
			dx := x
			if rightToLeft {
				dx = w - 1 - x
			}
			s := raw[(y*w+x)*pb:]
			var c [4]byte
			switch base {
			case 1:
				idx := int(s[0])
				if pb == 2 {
					idx = int(binary.LittleEndian.Uint16(s))
				}
				if idx < len(palette) {
					c = palette[idx]
				}
			case 2:
				c = tgaColor(s, depth, useAlpha)
			case 3:
				c = [4]byte{s[0], s[0], s[0], 255}
				if pb == 2 {
					c[3] = s[1]
				}
			}
			if !useAlpha {
				c[3] = 255
			} else if c[3] != 0 {
				anyAlpha = true
			}
			copy(img.Pix[dy*img.Stride+dx*4:], c[:])
		}
	}
	if useAlpha && !anyAlpha {
		// Many writers declare an alpha channel and leave it empty.
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	return img, nil
}

func tgaColor(s []byte, bits int, alpha bool) [4]byte {
	switch bits {
	case 15, 16:
		v := binary.LittleEndian.Uint16(s)
		r, g, b := byte(v>>10&31), byte(v>>5&31), byte(v&31)
		a := byte(255)
		if bits == 16 && alpha && v&0x8000 == 0 {
			a = 0
		}
		return [4]byte{r<<3 | r>>2, g<<3 | g>>2, b<<3 | b>>2, a}
	case 24:
		return [4]byte{s[2], s[1], s[0], 255}
	case 32:
		return [4]byte{s[2], s[1], s[0], s[3]}
	}
	return [4]byte{0, 0, 0, 255}
}

// ---------------------------------------------------------------- PSD / PSB

// decodePSDComposite reads the flattened image Photoshop stores after the
// layers (present when "Maximize compatibility" is on). RGB and grayscale,
// 8 or 16 bits, raw or PackBits.
func decodePSDComposite(r io.Reader) (*image.NRGBA, error) {
	var hd [26]byte
	if _, e := io.ReadFull(r, hd[:]); e != nil {
		return nil, e
	}
	if string(hd[:4]) != "8BPS" {
		return nil, errors.New("not a PSD file")
	}
	be := binary.BigEndian
	version := be.Uint16(hd[4:])
	if version != 1 && version != 2 {
		return nil, errors.New("unsupported PSD version")
	}
	psb := version == 2
	channels := int(be.Uint16(hd[12:]))
	h, w := int(be.Uint32(hd[14:])), int(be.Uint32(hd[18:]))
	depth, mode := int(be.Uint16(hd[22:])), int(be.Uint16(hd[24:]))
	if w <= 0 || h <= 0 || int64(w)*int64(h) > maxSDRPixels {
		return nil, errors.New("invalid PSD dimensions")
	}
	if depth != 8 && depth != 16 {
		return nil, fmt.Errorf("unsupported PSD depth %d", depth)
	}
	color := 0
	switch mode {
	case 3:
		color = 3
	case 1:
		color = 1
	default:
		return nil, fmt.Errorf("unsupported PSD color mode %d", mode)
	}
	if channels < color {
		return nil, errors.New("invalid PSD channel count")
	}
	skip := func(n int64) error {
		_, e := io.CopyN(io.Discard, r, n)
		return e
	}
	readLen := func(wide bool) (int64, error) {
		if wide {
			var v [8]byte
			_, e := io.ReadFull(r, v[:])
			return int64(be.Uint64(v[:])), e
		}
		var v [4]byte
		_, e := io.ReadFull(r, v[:])
		return int64(be.Uint32(v[:])), e
	}
	// Color mode data, image resources.
	for i := 0; i < 2; i++ {
		n, e := readLen(false)
		if e != nil || n < 0 {
			return nil, errors.New("truncated PSD")
		}
		if e = skip(n); e != nil {
			return nil, e
		}
	}
	// Layer and mask section: a negative layer count means the first extra
	// channel of the merged image is its transparency.
	mergedAlpha := false
	n, e := readLen(psb)
	if e != nil || n < 0 {
		return nil, errors.New("truncated PSD")
	}
	if n > 0 {
		used := int64(0)
		li, e := readLen(psb)
		if e != nil {
			return nil, e
		}
		used += 4
		if psb {
			used += 4
		}
		if li >= 2 {
			var c [2]byte
			if _, e = io.ReadFull(r, c[:]); e != nil {
				return nil, e
			}
			mergedAlpha = int16(be.Uint16(c[:])) < 0
			used += 2
		}
		if n-used < 0 {
			return nil, errors.New("invalid PSD layer section")
		}
		if e = skip(n - used); e != nil {
			return nil, e
		}
	}
	var cb [2]byte
	if _, e = io.ReadFull(r, cb[:]); e != nil {
		return nil, e
	}
	compression := be.Uint16(cb[:])
	bps := depth / 8
	rowBytes := w * bps
	use := color
	if mergedAlpha && channels > color {
		use = color + 1
	}
	planes := make([][]byte, use)
	for i := range planes {
		planes[i] = make([]byte, rowBytes*h)
	}
	switch compression {
	case 0:
		for c := 0; c < use; c++ {
			if _, e = io.ReadFull(r, planes[c]); e != nil {
				return nil, e
			}
		}
	case 1:
		cw := 2
		if psb {
			cw = 4
		}
		counts := make([]byte, channels*h*cw)
		if _, e = io.ReadFull(r, counts); e != nil {
			return nil, e
		}
		buf := []byte{}
		for c := 0; c < use; c++ {
			for y := 0; y < h; y++ {
				k := (c*h + y) * cw
				m := int(be.Uint16(counts[k:]))
				if psb {
					m = int(be.Uint32(counts[k:]))
				}
				if cap(buf) < m {
					buf = make([]byte, m)
				}
				buf = buf[:m]
				if _, e = io.ReadFull(r, buf); e != nil {
					return nil, e
				}
				if e = unpackBits(buf, planes[c][y*rowBytes:(y+1)*rowBytes]); e != nil {
					return nil, e
				}
			}
		}
	default:
		return nil, fmt.Errorf("unsupported PSD compression %d", compression)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	at := func(c, i int) byte { return planes[c][i*bps] } // 16-bit: high byte
	for i := 0; i < w*h; i++ {
		d := img.Pix[i*4:]
		if color == 3 {
			d[0], d[1], d[2] = at(0, i), at(1, i), at(2, i)
		} else {
			v := at(0, i)
			d[0], d[1], d[2] = v, v, v
		}
		d[3] = 255
		if use > color {
			d[3] = at(color, i)
		}
	}
	return img, nil
}

const maxSDRPixels = 100000000

func unpackBits(src, dst []byte) error {
	o := 0
	for i := 0; i < len(src) && o < len(dst); {
		n := int(int8(src[i]))
		i++
		switch {
		case n >= 0:
			if i+n+1 > len(src) || o+n+1 > len(dst) {
				return errors.New("invalid PackBits data")
			}
			copy(dst[o:], src[i:i+n+1])
			i += n + 1
			o += n + 1
		case n != -128:
			if i >= len(src) || o-n+1 > len(dst) {
				return errors.New("invalid PackBits data")
			}
			for j := 0; j < -n+1; j++ {
				dst[o+j] = src[i]
			}
			i++
			o += -n + 1
		}
	}
	if o != len(dst) {
		return errors.New("short PackBits row")
	}
	return nil
}
