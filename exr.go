package main

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"
)

type exrChannel struct {
	Name         string
	Kind, XS, YS int
}
type exrHeader struct {
	X, Y, W, H, Compression int
	Flags                   uint32
	Channels                []exrChannel
	Space, ColorSource      string
	Offset                  int64
}

func strz(b *bufio.Reader) (string, error) {
	s, e := b.ReadSlice(0)
	if e != nil {
		return "", e
	}
	return string(s[:len(s)-1]), nil
}
func parseEXR(f *os.File) (exrHeader, error) {
	h := exrHeader{Space: "ACEScg (assumed)", Compression: -1}
	r := bufio.NewReaderSize(f, 65536)
	var magic [8]byte
	if _, e := io.ReadFull(r, magic[:]); e != nil || le.Uint32(magic[:4]) != 20000630 {
		return h, errors.New("invalid EXR magic")
	}
	h.Flags = le.Uint32(magic[4:])
	if h.Flags&255 != 2 || h.Flags&0x1800 != 0 || h.Flags&0x200 != 0 {
		return h, errors.New("tiled, deep or multipart EXR requires extended decoder")
	}
	var tag, primaries string
	var aces bool
	used := 8
	for {
		name, e := strz(r)
		if e != nil {
			return h, e
		}
		used += len(name) + 1
		if name == "" {
			break
		}
		typ, e := strz(r)
		if e != nil {
			return h, e
		}
		var sz [4]byte
		if _, e = io.ReadFull(r, sz[:]); e != nil {
			return h, e
		}
		n := int(le.Uint32(sz[:]))
		if n > 8<<20 || used+n > 16<<20 {
			return h, errors.New("EXR header too large")
		}
		v := make([]byte, n)
		if _, e = io.ReadFull(r, v); e != nil {
			return h, e
		}
		used += len(typ) + 1 + 4 + n
		if typ == "string" && colorTagKey(name) {
			if t := parseColorTag(string(v)); t != "" {
				tag = t
			}
		}
		switch name {
		case "dataWindow":
			if n == 16 {
				x, y, x1, y1 := int(int32(le.Uint32(v))), int(int32(le.Uint32(v[4:]))), int(int32(le.Uint32(v[8:]))), int(int32(le.Uint32(v[12:])))
				h.X, h.Y, h.W, h.H = x, y, x1-x+1, y1-y+1
			}
		case "compression":
			if n == 1 {
				h.Compression = int(v[0])
			}
		case "chromaticities":
			if n == 32 {
				var xy [8]float32
				for i := range xy {
					xy[i] = math.Float32frombits(le.Uint32(v[i*4:]))
				}
				primaries = identifyPrimaries(xy, "Unknown primaries (linear sRGB assumed)")
			}
		case "acesImageContainerFlag":
			if n == 4 && le.Uint32(v) == 1 {
				aces = true
			}
		case "channels":
			for len(v) > 0 && v[0] != 0 {
				i := bytes.IndexByte(v, 0)
				if i < 1 || i+17 > len(v) {
					return h, errors.New("invalid EXR channel")
				}
				c := exrChannel{string(v[:i]), int(le.Uint32(v[i+1:])), int(le.Uint32(v[i+9:])), int(le.Uint32(v[i+13:]))}
				if c.Kind > 2 || c.XS < 1 || c.YS < 1 || c.XS > 65536 || c.YS > 65536 {
					return h, errors.New("invalid EXR channel sampling")
				}
				h.Channels = append(h.Channels, c)
				v = v[i+17:]
				if len(h.Channels) > 1024 {
					return h, errors.New("too many EXR channels")
				}
			}
		}
	}
	h.Space, h.ColorSource = resolveColor(tag, primaries, aces, h.Space)
	h.Offset = int64(used)
	if h.W <= 0 || h.H <= 0 || len(h.Channels) == 0 || h.Compression < 0 {
		return h, errors.New("incomplete EXR header")
	}
	return h, nil
}
func exrLayers(ch []exrChannel) []string {
	m := map[string]bool{}
	for _, c := range ch {
		n := c.Name
		layer := "RGB"
		if i := strings.LastIndex(n, "."); i >= 0 {
			layer, n = n[:i], n[i+1:]
		}
		if n == "R" || n == "G" || n == "B" || n == "A" || n == "Y" {
			m[layer] = true
		} else {
			m[c.Name] = true
		}
	}
	a := []string{}
	for s := range m {
		a = append(a, s)
	}
	sort.Strings(a)
	for i, s := range a {
		if s == "RGB" {
			copy(a[1:i+1], a[:i])
			a[0] = s
			break
		}
	}
	return a
}
func pickEXR(ch []exrChannel, layer string) (string, map[string]int, bool) {
	layers := exrLayers(ch)
	if len(layers) == 0 {
		return "", nil, false
	}
	if layer == "" {
		layer = layers[0]
	}
	m := map[string]int{}
	alpha := false
	for _, c := range ch {
		n := c.Name
		prefix := ""
		if layer != "RGB" {
			prefix = layer + "."
		}
		if strings.HasPrefix(n, prefix) {
			s := strings.TrimPrefix(n, prefix)
			switch s {
			case "R":
				m[n] = 0
			case "G":
				m[n] = 1
			case "B":
				m[n] = 2
			case "A":
				m[n] = 3
				alpha = true
			case "Y":
				m[n] = 4
			}
		}
		if n == layer && layer != "RGB" {
			m[n] = 4
		}
	}
	if len(m) == 0 {
		if layer != layers[0] {
			return pickEXR(ch, layers[0])
		}
		for _, c := range ch {
			if c.Name == layer {
				m[c.Name] = 4
				break
			}
		}
		if len(m) == 0 {
			m[ch[0].Name] = 4
		}
	}
	return layer, m, alpha
}
func countSamples(a, n, s int) int {
	d := ((a % s) + s) % s
	first := (s - d) % s
	if first >= n {
		return 0
	}
	return 1 + (n-1-first)/s
}
func exrBytes(c exrChannel) int {
	if c.Kind == 1 {
		return 2
	}
	return 4
}
func unpackEXR(src []byte, want, compression int) ([]byte, error) {
	if len(src) == want {
		return src, nil
	}
	if len(src) > want || want < 0 {
		return nil, errors.New("invalid EXR block size")
	}
	var tmp []byte
	switch compression {
	case 2, 3:
		r, e := zlib.NewReader(bytes.NewReader(src))
		if e != nil {
			return nil, e
		}
		tmp = make([]byte, want)
		_, e = io.ReadFull(r, tmp)
		if e == nil {
			var tail [1]byte
			n, err := r.Read(tail[:])
			if n != 0 || err != io.EOF {
				e = errors.New("invalid decoded EXR block length")
			}
		}
		r.Close()
		if e != nil {
			return nil, e
		}
	case 1:
		tmp = make([]byte, 0, want)
		for len(src) > 0 {
			n := int(int8(src[0]))
			src = src[1:]
			if n < 0 {
				n = -n
				if n > len(src) || len(tmp)+n > want {
					return nil, errors.New("bad EXR RLE")
				}
				tmp = append(tmp, src[:n]...)
				src = src[n:]
			} else {
				n++
				if len(src) == 0 || len(tmp)+n > want {
					return nil, errors.New("bad EXR RLE")
				}
				for i := 0; i < n; i++ {
					tmp = append(tmp, src[0])
				}
				src = src[1:]
			}
		}
	default:
		return nil, errors.New("unsupported EXR compression")
	}
	if len(tmp) != want {
		return nil, errors.New("invalid decoded EXR block")
	}
	for i := 1; i < len(tmp); i++ {
		tmp[i] = tmp[i-1] + tmp[i] - 128
	}
	out := make([]byte, want)
	mid := (want + 1) / 2
	for i := 0; i < want/2; i++ {
		out[i*2] = tmp[i]
		out[i*2+1] = tmp[mid+i]
	}
	if want%2 != 0 {
		out[want-1] = tmp[mid-1]
	}
	return out, nil
}
func readEXR(path string, limit, mw, mh int, layer string) (*linearImage, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	h, e := parseEXR(f)
	if e != nil {
		return nil, e
	}
	block := 1
	if h.Compression == 3 {
		block = 16
	}
	if h.Compression > 3 {
		return nil, fmt.Errorf("EXR compression %d needs extended decoder", h.Compression)
	}
	w, ht, e := linearSize(h.W, h.H, limit, mw, mh)
	if e != nil {
		return nil, e
	}
	layer, sel, alpha := pickEXR(h.Channels, layer)
	l := &linearImage{W: w, H: ht, OW: h.W, OH: h.H, Data: make([]float32, w*ht*4), Space: h.Space, ColorSource: h.ColorSource, Codec: []string{"None", "RLE", "ZIPS", "ZIP"}[h.Compression], Layer: layer, Layers: exrLayers(h.Channels), HasAlpha: alpha}
	for i := 3; i < len(l.Data); i += 4 {
		l.Data[i] = 1
	}
	for _, c := range h.Channels {
		if _, ok := sel[c.Name]; ok && (c.XS != 1 || c.YS != 1) {
			return nil, errors.New("subsampled display channel unsupported")
		}
	}
	nblocks := (h.H + block - 1) / block
	if nblocks > 200000 {
		return nil, errors.New("too many EXR blocks")
	}
	table := make([]byte, nblocks*8)
	if _, e = f.ReadAt(table, h.Offset); e != nil {
		return nil, e
	}
	seen := make([]bool, nblocks)
	type chunk struct {
		off                 int64
		y, rows, want, size int
	}
	chunks := make([]chunk, 0, nblocks)
	var bh [8]byte
	for bi := 0; bi < nblocks; bi++ {
		off := int64(le.Uint64(table[bi*8:]))
		if off < h.Offset+int64(len(table)) {
			return nil, errors.New("invalid EXR offset")
		}
		if _, e = f.ReadAt(bh[:], off); e != nil {
			return nil, e
		}
		y := int(int32(le.Uint32(bh[:]))) - h.Y
		if y < 0 || y >= h.H || y%block != 0 || seen[y/block] {
			return nil, errors.New("invalid EXR scanline")
		}
		seen[y/block] = true
		rows := block
		if y+rows > h.H {
			rows = h.H - y
		}
		want := 0
		for _, c := range h.Channels {
			want += countSamples(h.X, h.W, c.XS) * countSamples(h.Y+y, rows, c.YS) * exrBytes(c)
		}
		size := int(le.Uint32(bh[4:]))
		if want > 128<<20 || size < 0 || size > want {
			return nil, errors.New("invalid EXR block length")
		}
		chunks = append(chunks, chunk{off, y, rows, want, size})
	}
	xs := make([]int, w)
	for dx := range xs {
		xs[dx] = (dx*h.W + w - 1) / w
	}
	errs := make([]error, nblocks)
	parallelRange(nblocks, h.W*h.H, func(start, end int) {
		for bi := start; bi < end; bi++ {
			c := chunks[bi]
			off, y, rows, want, size := c.off, c.y, c.rows, c.want, c.size
			// Skip chunks not sampled by the preview.
			first := 0
			if y > 0 {
				first = ((y-1)*ht)/h.H + 1
			}
			if (first*h.H+ht-1)/ht >= y+rows {
				continue
			}
			src := make([]byte, size)
			if _, err := f.ReadAt(src, off+8); err != nil {
				errs[bi] = err
				continue
			}
			data, err := unpackEXR(src, want, h.Compression)
			if err != nil {
				errs[bi] = err
				continue
			}
			pos := 0
			for row := 0; row < rows; row++ {
				sy := y + row
				dy := sy * ht / h.H
				keep := sy == (dy*h.H+ht-1)/ht
				for _, c := range h.Channels {
					if (h.Y+sy)%c.YS != 0 {
						continue
					}
					nb := exrBytes(c)
					n := countSamples(h.X, h.W, c.XS)
					if k, ok := sel[c.Name]; ok && keep {
						for dx := 0; dx < w; dx++ {
							sx := xs[dx]
							at := pos + sx*nb
							var v float32
							if c.Kind == 1 {
								v = halfFloat(le.Uint16(data[at:]))
							} else if c.Kind == 2 {
								v = math.Float32frombits(le.Uint32(data[at:]))
							} else {
								v = float32(le.Uint32(data[at:]))
							}
							idx := (dy*w + dx) * 4
							if k == 4 {
								l.Data[idx], l.Data[idx+1], l.Data[idx+2] = v, v, v
							} else {
								l.Data[idx+k] = v
							}
						}
					}
					pos += n * nb
				}
			}
		}
	})
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return l, nil
}
