package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// Scene-linear pixels, independent of the display transform. Alpha is straight.
type linearImage struct {
	W, H, OW, OH        int
	Data                []float32
	Space, Codec, Layer string
	Layers              []string
	HasAlpha            bool
	ColorSource         string
	fromCore            bool // internal decoder provenance; not a color attribute
	DataWindow, DisplayWindow, ViewWindow exrWindow
}
type colorLook struct {
	Input, View, Channel, Layer string
	EV                          int
	Gamma, Sat                  int
}

var defaultLook = colorLook{Input: "Auto", View: "sRGB", Channel: "RGB", Gamma: 100, Sat: 100}

func isHDR(path string) bool {
	e := strings.ToLower(filepath.Ext(path))
	return e == ".exr" || e == ".hdr" || e == ".hdri" || e == ".rgbe" || e == ".pic" || e == ".dpx" || e == ".cin"
}
func isRaw(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".dng", ".cr2", ".cr3", ".nef", ".nrw", ".arw", ".srf", ".sr2", ".raf", ".orf", ".rw2", ".pef", ".srw", ".rwl", ".3fr", ".iiq", ".erf", ".mrw", ".kdc", ".mos", ".x3f":
		return true
	}
	return false
}

const maxLinearPixels = 34000000

func linearSize(w, h, limit, mw, mh int) (int, int, error) {
	if w <= 0 || h <= 0 || w > 200000 || h > 200000 || int64(w)*int64(h) > 1000000000 {
		return 0, 0, errors.New("invalid image dimensions")
	}
	if mw > 0 && mh > 0 {
		w, h = fitExport(w, h, mw, mh)
	} else if limit > 0 {
		w, h = fitExport(w, h, limit, limit)
	}
	if int64(w)*int64(h) > maxLinearPixels {
		return 0, 0, errors.New("float image exceeds memory limit")
	}
	return w, h, nil
}
func chooseInput(l *linearImage, look colorLook) string {
	if look.Input == "" || look.Input == "Auto" {
		return l.Space
	}
	return look.Input
}
func sanitize(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	if math.IsInf(v, 1) {
		return 1e10
	}
	if math.IsInf(v, -1) {
		return -1e10
	}
	return v
}
func srgb(v float64) float64 {
	if v <= 0.0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}
func toSRGB(r, g, b float64, space string) (float64, float64, float64) {
	switch space {
	case "ACEScg", "ACEScg (assumed)":
		return 1.70505*r - .62179*g - .08326*b, -.13026*r + 1.14080*g - .01055*b, -.02400*r - .12897*g + 1.15297*b
	case "ACES2065-1":
		return 2.52169*r - 1.13413*g - .38756*b, -.27648*r + 1.37272*g - .09624*b, -.01538*r - .15298*g + 1.16835*b
	}
	return r, g, b
}
func byteClamp(v float64) byte {
	if math.IsNaN(v) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return byte(v*255 + .5)
}

// Build a display-referred BGRA texture; ACES views use acesReference.
// A LUT avoids per-pixel pow; the original FP32 buffer remains intact.
func displayLinear(l *linearImage, look colorLook) []byte {
	out := make([]byte, l.W*l.H*4)
	space := chooseInput(l, look)
	// Log film scans: ADX10 code values -> ACES2065-1 before the view.
	adx := space == adx10Space && look.View != "Raw"
	if adx {
		initADX()
		space = "ACES2065-1"
	}
	acesView := strings.HasPrefix(look.View, "ACES ")
	if acesView {
		initACES()
	}
	ev := math.Exp2(float64(look.EV) / 10)
	gamma := float64(look.Gamma) / 100
	if gamma <= 0 {
		gamma = 1
	}
	const steps = 16384
	var lut [steps + 1]byte
	for i := range lut {
		v := float64(i) / steps
		if gamma != 1 {
			v = math.Pow(v, 1/gamma)
		}
		if look.View == "ACES Rec.709" {
			v = math.Pow(v, 1.0/2.4)
		} else if look.View == "Rec.709" {
			if v < .018 {
				v *= 4.5
			} else {
				v = 1.099*math.Pow(v, .45) - .099
			}
		} else if look.View != "Raw" {
			v = srgb(v)
		}
		lut[i] = byteClamp(v)
	}
	quant := func(v float64) byte {
		if !(v > 0) {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return lut[int(v*steps+.5)]
	}
	parallelRange(l.H, l.W*l.H, func(start, end int) {
		for i := start * l.W * 4; i < end*l.W*4; i += 4 {
			r, g, b, a := sanitize(float64(l.Data[i])), sanitize(float64(l.Data[i+1])), sanitize(float64(l.Data[i+2])), sanitize(float64(l.Data[i+3]))
			if look.Channel == "A" {
				v := byteClamp(a)
				out[i], out[i+1], out[i+2], out[i+3] = v, v, v, 255
				continue
			}
			if adx {
				r, g, b = adx10ToAP0(r, g, b)
			}
			if !acesView && look.View != "Raw" {
				r, g, b = toSRGB(r, g, b, space)
			}
			r *= ev
			g *= ev
			b *= ev
			if acesView {
				r, g, b = acesReference(r, g, b, space)
			} else if look.View == "Filmic" {
				lum := .2126*r + .7152*g + .0722*b
				if lum > 0 {
					f := 1 / (1 + lum)
					r *= f
					g *= f
					b *= f
				}
			}
			if look.Sat != 100 {
				lum := .2126*r + .7152*g + .0722*b
				sat := float64(look.Sat) / 100
				r = lum + (r-lum)*sat
				g = lum + (g-lum)*sat
				b = lum + (b-lum)*sat
			}
			switch look.Channel {
			case "R":
				g, b = r, r
			case "G":
				r, b = g, g
			case "B":
				r, g = b, b
			}
			// Viewer displays RGB (including hidden RGB under alpha), with A available separately.
			out[i], out[i+1], out[i+2], out[i+3] = quant(b), quant(g), quant(r), 255
		}
	})
	return out
}
func readHDR(path string, limit, mw, mh int) (*linearImage, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return decodeRGBE(f, limit, mw, mh)
}
func decodeRGBE(r io.Reader, limit, mw, mh int) (*linearImage, error) {
	b := bufio.NewReader(r)
	first, e := b.ReadString('\n')
	if e != nil || !(strings.HasPrefix(first, "#?RADIANCE") || strings.HasPrefix(first, "#?RGBE")) {
		return nil, errors.New("invalid Radiance header")
	}
	format := ""
	space := "Linear sRGB (assumed)"
	var metadata colorMetadata
	for i := 0; i < 1024; i++ {
		s, e := b.ReadString('\n')
		if e != nil || len(s) > 65536 {
			return nil, errors.New("invalid Radiance header")
		}
		s = strings.TrimSpace(s)
		if s == "" {
			break
		}
		if k, v, ok := strings.Cut(s, "="); ok {
			metadata.add(k, v)
		}
		if strings.HasPrefix(s, "FORMAT=") {
			format = strings.TrimPrefix(s, "FORMAT=")
		}
		if strings.HasPrefix(s, "PRIMARIES=") {
			vs := strings.Fields(strings.TrimPrefix(s, "PRIMARIES="))
			if len(vs) == 8 {
				var xy [8]float32
				for j, v := range vs {
					n, _ := strconv.ParseFloat(v, 32)
					xy[j] = float32(n)
				}
				metadata.primaries = identifyPrimaries(xy, "Unknown primaries (linear sRGB assumed)")
			}
		}
	}
	if format != "32-bit_rle_rgbe" {
		return nil, fmt.Errorf("unsupported HDR format %s", format)
	}
	line, e := b.ReadString('\n')
	if e != nil {
		return nil, e
	}
	fields := strings.Fields(line)
	if len(fields) != 4 {
		return nil, errors.New("invalid HDR resolution")
	}
	if len(fields[0]) != 2 || len(fields[2]) != 2 || strings.Contains(fields[0], fields[2][1:]) {
		return nil, errors.New("invalid HDR axes")
	}
	major, e1 := strconv.Atoi(fields[1])
	minor, e2 := strconv.Atoi(fields[3])
	if e1 != nil || e2 != nil {
		return nil, errors.New("invalid HDR dimensions")
	}
	ow, oh := minor, major
	if fields[0][1] == 'X' {
		ow, oh = major, minor
	}
	if fields[0][1] != 'X' && fields[0][1] != 'Y' || fields[2][1] != 'X' && fields[2][1] != 'Y' {
		return nil, errors.New("invalid HDR axes")
	}
	w, h, e := linearSize(ow, oh, limit, mw, mh)
	if e != nil {
		return nil, e
	}
	space, source := metadata.resolve(space)
	l := &linearImage{ColorSource: source, W: w, H: h, OW: ow, OH: oh, Data: make([]float32, w*h*4), Space: space, Codec: "RGBE", Layers: []string{"RGB"}}
	scan := make([]byte, minor*4)
	var literal [128]byte
	var exp [256]float32
	for i := 1; i < 256; i++ {
		exp[i] = float32(math.Ldexp(1, i-136))
	}
	var head [4]byte
	coord := func(axis string, k, n int) int {
		if axis == "-X" || axis == "+Y" {
			return n - 1 - k
		}
		return k
	}
	for y := 0; y < major; y++ {
		if _, e = io.ReadFull(b, head[:]); e != nil {
			return nil, e
		}
		if minor >= 8 && minor <= 32767 && head[0] == 2 && head[1] == 2 && head[2]&128 == 0 {
			if int(head[2])*256+int(head[3]) != minor {
				return nil, errors.New("invalid HDR scanline")
			}
			for c := 0; c < 4; c++ {
				for x := 0; x < minor; {
					v, e := b.ReadByte()
					if e != nil || v == 0 {
						return nil, errors.New("invalid HDR RLE")
					}
					n := int(v)
					if n > 128 {
						n -= 128
						z, e := b.ReadByte()
						if e != nil || x+n > minor {
							return nil, errors.New("invalid HDR RLE")
						}
						for j := 0; j < n; j++ {
							scan[(x+j)*4+c] = z
						}
					} else {
						if x+n > minor {
							return nil, errors.New("invalid HDR literal")
						}
						if _, e := io.ReadFull(b, literal[:n]); e != nil {
							return nil, e
						}
						for j, z := range literal[:n] {
							scan[(x+j)*4+c] = z
						}
					}
					x += n
				}
			}
		} else { // legacy RGBE run coding
			x, shift := 0, 0
			for {
				if head[0] == 1 && head[1] == 1 && head[2] == 1 {
					if x == 0 || shift > 24 {
						return nil, errors.New("invalid old HDR run")
					}
					n := int(head[3]) << shift
					if n > minor-x {
						return nil, errors.New("invalid old HDR run")
					}
					for j := 0; j < n; j++ {
						copy(scan[(x+j)*4:], scan[(x-1)*4:x*4])
					}
					x += n
					shift += 8
				} else {
					copy(scan[x*4:], head[:])
					x++
					shift = 0
				}
				if x >= minor {
					break
				}
				if _, e = io.ReadFull(b, head[:]); e != nil {
					return nil, e
				}
			}
		}
		a := coord(fields[0], y, major)
		if fields[0][1] == 'Y' {
			d := a * h / oh
			if a != (d*oh+h-1)/h {
				continue
			}
		} else {
			d := a * w / ow
			if a != (d*ow+w-1)/w {
				continue
			}
		}
		for x := 0; x < minor; x++ {
			c := coord(fields[2], x, minor)
			ox, oy := c, a
			if fields[0][1] == 'X' {
				ox, oy = a, c
			}
			dx, dy := ox*w/ow, oy*h/oh
			if ox != (dx*ow+w-1)/w || oy != (dy*oh+h-1)/h {
				continue
			}
			i := (dy*w + dx) * 4
			j := x * 4
			if scan[j+3] != 0 {
				v := exp[scan[j+3]]
				for k := 0; k < 3; k++ {
					l.Data[i+k] = float32(scan[j+k]) * v
				}
			}
			l.Data[i+3] = 1
		}
	}
	return l, nil
}
func identifyPrimaries(x [8]float32, fallback string) string {
	for _, v := range []struct {
		s string
		c [8]float32
	}{{"ACEScg", [8]float32{.713, .293, .165, .830, .128, .044, .32168, .33767}}, {"ACES2065-1", [8]float32{.7347, .2653, 0, 1, .0001, -.077, .32168, .33767}}, {"Linear sRGB", [8]float32{.64, .33, .30, .60, .15, .06, .3127, .329}}} {
		ok := true
		for i := range x {
			if d := math.Abs(float64(x[i] - v.c[i])); math.IsNaN(d) || d > .006 {
				ok = false
			}
		}
		if ok {
			return v.s
		}
	}
	return fallback
}
func halfFloat(x uint16) float32 {
	sign := uint32(x&0x8000) << 16
	exp := uint32(x>>10) & 31
	mant := uint32(x & 1023)
	if exp == 0 {
		if mant == 0 {
			return math.Float32frombits(sign)
		}
		v := float32(math.Ldexp(float64(mant), -24))
		if sign != 0 {
			return -v
		}
		return v
	}
	if exp == 31 {
		return math.Float32frombits(sign | 0x7f800000 | mant<<13)
	}
	return math.Float32frombits(sign | ((exp + 112) << 23) | mant<<13)
}

var le = binary.LittleEndian

// Limit concurrent CPU workers to leave capacity for UI and neighbour decoding.
func parallelRange(n, work int, f func(int, int)) {
	workers := min(6, min(runtime.GOMAXPROCS(0), n))
	if work < 65536 || workers < 2 {
		f(0, n)
		return
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		a, b := i*n/workers, (i+1)*n/workers
		wg.Add(1)
		go func() { defer wg.Done(); f(a, b) }()
	}
	wg.Wait()
}
