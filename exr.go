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
// EXR windows use absolute pixel coordinates, with an exclusive upper edge.
type exrWindow struct { X, Y, W, H int }

func (b exrWindow) valid() bool { return b.W > 0 && b.H > 0 }
func (b exrWindow) union(c exrWindow) exrWindow {
	if !b.valid() { return c }
	if !c.valid() { return b }
	x, y := min(b.X, c.X), min(b.Y, c.Y)
	return exrWindow{x, y, max(b.X+b.W, c.X+c.W)-x, max(b.Y+b.H, c.Y+c.H)-y}
}
func exrView(data, display exrWindow, overscan []bool) exrWindow {
	if !display.valid() { display = data }
	if len(overscan) > 0 && overscan[0] { return display.union(data) }
	return display
}
func exrBox(v []byte) exrWindow {
	x, y := int(int32(le.Uint32(v))), int(int32(le.Uint32(v[4:])))
	return exrWindow{x, y, int(int32(le.Uint32(v[8:])))-x+1, int(int32(le.Uint32(v[12:])))-y+1}
}
// sampleEXR maps a source coordinate to the same ceil-based nearest sample
// used by the native decoder before window support was added.
func sampleEXR(pos, extent, size int) (int, bool) {
	if pos < 0 || pos >= extent { return 0, false }
	i := pos*size/extent
	return i, pos == (i*extent+size-1)/size
}

type exrHeader struct {
	X, Y, W, H, Compression int
	Display                 exrWindow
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
	var metadata colorMetadata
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
		if typ == "string" {
			metadata.add(name, string(v))
		}
		switch name {
		case "dataWindow":
			if n == 16 {
				b := exrBox(v)
				h.X, h.Y, h.W, h.H = b.X, b.Y, b.W, b.H
			}
		case "displayWindow":
			if n == 16 { h.Display = exrBox(v) }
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
				metadata.primaries = identifyPrimaries(xy, "Unknown primaries (linear sRGB assumed)")
			}
		case "acesImageContainerFlag":
			if n == 4 && le.Uint32(v) == 1 {
				metadata.aces = true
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
	h.Space, h.ColorSource = metadata.resolve(h.Space)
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
func readEXR(path string, limit, mw, mh int, layer string, overscan ...bool) (*linearImage, error) {
	out, err := readEXRBatch(path, limit, mw, mh, []string{layer}, nil, overscan...)
	if err != nil { return nil, err }
	return out[0], nil
}

// Batch reads share the header, chunk table and decompression. Each output
// owns only its sampled linear RGBA image; no full-sized AOV is retained.
func readEXRBatch(path string, limit, mw, mh int, layers []string, done <-chan struct{}, overscan ...bool) ([]*linearImage, error) {
	if len(layers) == 0 || len(layers) > 12 { return nil, errors.New("invalid EXR batch size") }
	if exrBatchCancelled(done) { return nil, errEXRBatchCancelled }
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	h, e := parseEXR(f)
	if e != nil {
		return nil, e
	}
	return readEXRBatchFrom(f,h,limit,mw,mh,layers,done,overscan...)
}

// The policy dispatcher can reuse this already-open handle and parsed header
// rather than reopening the native decoder on fallback.
func readEXRBatchFrom(f *os.File,h exrHeader,limit,mw,mh int,layers []string,done <-chan struct{},overscan ...bool) ([]*linearImage,error) {
	if len(layers)==0||len(layers)>12 {return nil,errors.New("invalid EXR batch size")}
	if exrBatchCancelled(done) {return nil,errEXRBatchCancelled}
	block := 1
	if h.Compression == 3 {
		block = 16
	}
	if h.Compression > 3 {
		return nil, fmt.Errorf("EXR compression %d needs extended decoder", h.Compression)
	}
	data := exrWindow{h.X, h.Y, h.W, h.H}
	if !h.Display.valid() { h.Display = data }
	view := exrView(data, h.Display, overscan)
	if h.W > 200000 || h.H > 200000 || int64(h.W)*int64(h.H) > 1000000000 { return nil, errors.New("invalid EXR data window") }
	w, ht, e := linearSize(view.W, view.H, limit, mw, mh)
	if e != nil {
		return nil, e
	}
	if len(layers)>1 && int64(w)*int64(ht)*16*int64(len(layers))>64<<20 { return nil, errors.New("EXR batch output exceeds memory budget") }
	type binding struct { image *linearImage; component int }
	selected := make(map[string][]binding)
	out := make([]*linearImage, 0, len(layers))
	allLayers := exrLayers(h.Channels)
	for _, requested := range layers {
		layer, sel, alpha := pickEXR(h.Channels, requested)
		l := &linearImage{W: w, H: ht, OW: view.W, OH: view.H, DataWindow: data, DisplayWindow: h.Display, ViewWindow: view, Data: make([]float32, w*ht*4), Space: h.Space, ColorSource: h.ColorSource, Codec: []string{"None", "RLE", "ZIPS", "ZIP"}[h.Compression], Layer: layer, Layers: allLayers, HasAlpha: alpha}
		for _, c := range h.Channels {
			if k, ok := sel[c.Name]; ok {
				if c.XS != 1 || c.YS != 1 { return nil, errors.New("subsampled display channel unsupported") }
				selected[c.Name] = append(selected[c.Name], binding{l, k})
			}
		}
		// Outside the Data Window pixels remain transparent black.
		for dy := 0; dy < ht; dy++ {
			sy := view.Y + (dy*view.H+ht-1)/ht
			if sy < data.Y || sy >= data.Y+data.H { continue }
			for dx := 0; dx < w; dx++ {
				sx := view.X + (dx*view.W+w-1)/w
				if sx >= data.X && sx < data.X+data.W { l.Data[(dy*w+dx)*4+3] = 1 }
			}
		}
		out = append(out, l)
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
		if exrBatchCancelled(done) { return nil, errEXRBatchCancelled }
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
		xs[dx] = view.X-h.X + (dx*view.W+w-1)/w
	}
	errs := make([]error, nblocks)
	parallelRange(nblocks, h.W*h.H, func(start, end int) {
		for bi := start; bi < end; bi++ {
			if exrBatchCancelled(done) { return }
			c := chunks[bi]
			off, y, rows, want, size := c.off, c.y, c.rows, c.want, c.size
			// Skip chunks not sampled by the preview.
			firstY := max(0, y+h.Y-view.Y)
			lastY := min(view.H, y+rows+h.Y-view.Y)
			if firstY >= lastY { continue }
			first := 0
			if firstY > 0 { first = ((firstY-1)*ht)/view.H + 1 }
			if (first*view.H+ht-1)/ht >= lastY { continue }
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
				dy, keep := sampleEXR(sy+h.Y-view.Y, view.H, ht)
				for _, c := range h.Channels {
					if (h.Y+sy)%c.YS != 0 {
						continue
					}
					nb := exrBytes(c)
					n := countSamples(h.X, h.W, c.XS)
					if bindings := selected[c.Name]; len(bindings) != 0 && keep {
						for dx := 0; dx < w; dx++ {
							sx := xs[dx]
							if sx < 0 || sx >= h.W { continue }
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
							for _, b := range bindings {
								d := b.image.Data
								if b.component == 4 {
									d[idx], d[idx+1], d[idx+2] = v, v, v
								} else {
									d[idx+b.component] = v
								}
							}
						}
					}
					pos += n * nb
				}
			}
		}
	})
	if exrBatchCancelled(done) { return nil, errEXRBatchCancelled }
	for _, err := range errs {
		if err != nil { return nil, err }
	}
	return out, nil
}

var errEXRBatchCancelled = errors.New("EXR batch cancelled")

func exrBatchCancelled(done <-chan struct{}) bool {
	if done == nil { return false }
	select {
	case <-done:
		return true
	default:
		return false
	}
}
