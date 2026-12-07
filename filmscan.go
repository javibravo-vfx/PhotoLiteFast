package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// DPX (SMPTE 268M) and Kodak Cineon film scans.
//
// Log scans keep their normalized code values in linearImage.Data and are
// tagged adx10Space; displayLinear applies the ACES ADX10 input transform
// (the ADX10_to_ACES2065-1 transform OCIO ships as a builtin) on the way to
// the display, so the Input menu can still reinterpret the same pixels.
// Linear and video DPX are stored as scene-linear Rec.709 like Radiance HDR.

const adx10Space = "ADX10 (Cineon log)"

func isFilmScan(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".dpx", ".cin":
		return true
	}
	return false
}

func readFilmScan(path string, limit, mw, mh int) (*linearImage, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	return decodeFilmScan(b, limit, mw, mh)
}

func decodeFilmScan(b []byte, limit, mw, mh int) (*linearImage, error) {
	if len(b) < 4 {
		return nil, errors.New("not a DPX or Cineon file")
	}
	switch string(b[:4]) {
	case "SDPX":
		return decodeDPX(b, binary.BigEndian, limit, mw, mh)
	case "XPDS":
		return decodeDPX(b, binary.LittleEndian, limit, mw, mh)
	}
	switch binary.BigEndian.Uint32(b) {
	case 0x802A5FD7:
		return decodeCineon(b, binary.BigEndian, limit, mw, mh)
	case 0xD75F2A80:
		return decodeCineon(b, binary.LittleEndian, limit, mw, mh)
	}
	return nil, errors.New("not a DPX or Cineon file")
}

// scanLayout describes one interleaved image element.
type scanLayout struct {
	order    binary.ByteOrder
	data     []byte
	w, h, ch int
	bits     int
	shifts   []uint // 10-bit samples inside a 32-bit word, in sample order
	shift12  uint   // sample inside a 16-bit word (12-bit DPX, 10-bit Cineon)
	mask12   uint16
	max12    float32
	words10  bool
	packed   int // DPX packing 0: LSB-first bit stream in 32-bit words
	rowBytes int
	flipX    bool
	flipY    bool
	alpha    int // sample index of alpha, -1 when none
	rgb      [3]int
}

func (s *scanLayout) sample(row []byte, k int) float32 {
	switch {
	case s.packed > 0:
		pos := k * s.packed
		wi := pos / 32 * 4
		v := uint64(s.order.Uint32(row[wi:]))
		if pos%32+s.packed > 32 {
			v |= uint64(s.order.Uint32(row[wi+4:])) << 32
		}
		mask := uint64(1)<<s.packed - 1
		return float32((v>>(pos%32))&mask) / float32(mask)
	case s.words10:
		word := s.order.Uint32(row[(k/3)*4:])
		return float32((word>>s.shifts[k%3])&0x3ff) / 1023
	case s.bits == 8:
		return float32(row[k]) / 255
	case s.bits == 12:
		return float32((s.order.Uint16(row[k*2:])>>s.shift12)&s.mask12) / s.max12
	default:
		return float32(s.order.Uint16(row[k*2:])) / 65535
	}
}

// pickRowBytes chooses the line length that the file actually holds:
// the 32-bit padded line first, then an unpadded one, both plus the
// declared end-of-line padding.
func pickRowBytes(sampleBytes func(n int) int, w, ch, h, eol, offset, size int) (int, error) {
	if eol < 0 || eol > 1<<20 {
		eol = 0
	}
	raw := sampleBytes(w * ch)
	for _, r := range []int{(raw+3)/4*4 + eol, raw + eol} {
		if r > 0 && offset >= 0 && int64(offset)+int64(r)*int64(h-1)+int64(raw) <= int64(size) {
			return r, nil
		}
	}
	return 0, errors.New("film scan pixel data is truncated or uses an unsupported packing")
}

func (s *scanLayout) decode(limit, mw, mh int) (*linearImage, error) {
	w, h, e := linearSize(s.w, s.h, limit, mw, mh)
	if e != nil {
		return nil, e
	}
	l := &linearImage{W: w, H: h, OW: s.w, OH: s.h, Data: make([]float32, w*h*4), Layers: []string{"RGB"}, HasAlpha: s.alpha >= 0}
	parallelRange(h, w*h, func(start, end int) {
		for y := start; y < end; y++ {
			sy := y * s.h / h
			if s.flipY {
				sy = s.h - 1 - sy
			}
			row := s.data[sy*s.rowBytes:]
			for x := 0; x < w; x++ {
				sx := x * s.w / w
				if s.flipX {
					sx = s.w - 1 - sx
				}
				k := sx * s.ch
				i := (y*w + x) * 4
				l.Data[i] = s.sample(row, k+s.rgb[0])
				l.Data[i+1] = s.sample(row, k+s.rgb[1])
				l.Data[i+2] = s.sample(row, k+s.rgb[2])
				if s.alpha >= 0 {
					l.Data[i+3] = s.sample(row, k+s.alpha)
				} else {
					l.Data[i+3] = 1
				}
			}
		}
	})
	return l, nil
}

func decodeDPX(b []byte, order binary.ByteOrder, limit, mw, mh int) (*linearImage, error) {
	if len(b) < 852 {
		return nil, errors.New("truncated DPX header")
	}
	u32 := func(o int) int {
		v := order.Uint32(b[o:])
		if v == 0xffffffff {
			return -1
		}
		return int(v)
	}
	orientation := int(order.Uint16(b[768:]))
	w, h := u32(772), u32(776)
	el := 780
	descriptor, transfer, bits := int(b[el+20]), int(b[el+21]), int(b[el+23])
	packing, encoding := int(order.Uint16(b[el+24:])), int(order.Uint16(b[el+26:]))
	if encoding != 0 {
		return nil, errors.New("RLE-encoded DPX is not supported")
	}
	if w <= 0 || h <= 0 {
		return nil, errors.New("invalid DPX dimensions")
	}
	offset := u32(el + 28)
	if offset <= 0 {
		offset = u32(4)
	}
	s := &scanLayout{order: order, w: w, h: h, bits: bits, alpha: -1, rgb: [3]int{0, 1, 2}}
	switch descriptor {
	case 50:
		s.ch = 3
	case 51:
		s.ch, s.alpha = 4, 3
	case 52:
		s.ch, s.alpha, s.rgb = 4, 0, [3]int{3, 2, 1}
	case 1, 2, 3, 4, 6:
		s.ch, s.rgb = 1, [3]int{0, 0, 0}
	default:
		return nil, fmt.Errorf("unsupported DPX descriptor %d", descriptor)
	}
	var sampleBytes func(int) int
	switch bits {
	case 8:
		sampleBytes = func(n int) int { return n }
	case 10:
		// Filled method A (most files), method B, or packed.
		switch packing {
		case 0:
			s.packed = 10
			sampleBytes = func(n int) int { return (n*10 + 31) / 32 * 4 }
		case 1, 2:
			s.words10 = true
			s.shifts = []uint{22, 12, 2}
			if packing == 2 {
				s.shifts = []uint{20, 10, 0}
			}
			sampleBytes = func(n int) int { return (n + 2) / 3 * 4 }
		default:
			return nil, fmt.Errorf("unsupported DPX 10-bit packing %d", packing)
		}
	case 12:
		switch packing {
		case 0:
			s.packed = 12
			sampleBytes = func(n int) int { return (n*12 + 31) / 32 * 4 }
		case 1, 2:
			s.shift12, s.mask12, s.max12 = 4, 0xfff, 4095
			if packing == 2 {
				s.shift12 = 0
			}
			sampleBytes = func(n int) int { return n * 2 }
		default:
			return nil, fmt.Errorf("unsupported DPX 12-bit packing %d", packing)
		}
	case 16:
		sampleBytes = func(n int) int { return n * 2 }
	default:
		return nil, fmt.Errorf("unsupported DPX bit depth %d", bits)
	}
	var e error
	if s.rowBytes, e = pickRowBytes(sampleBytes, w, s.ch, h, u32(el+32), offset, len(b)); e != nil {
		return nil, e
	}
	s.data = b[offset:]
	switch orientation {
	case 1:
		s.flipX = true
	case 2:
		s.flipY = true
	case 3:
		s.flipX, s.flipY = true, true
	}
	l, e := s.decode(limit, mw, mh)
	if e != nil {
		return nil, e
	}
	l.Codec = fmt.Sprintf("DPX %d-bit", bits)
	switch {
	case transfer == 1 || transfer == 3:
		l.Space, l.ColorSource = adx10Space, "DPX transfer: "+dpxTransferName(transfer)
	case transfer == 2:
		l.Space, l.ColorSource = "Linear sRGB (assumed)", "DPX transfer: linear (primaries assumed Rec.709)"
	case transfer >= 4 && transfer <= 10 || transfer == 13:
		linearizeDisplay(l)
		l.Space, l.ColorSource = "Linear sRGB (assumed)", "DPX transfer: "+dpxTransferName(transfer)+" (decoded with the sRGB curve)"
	case bits == 10:
		l.Space, l.ColorSource = adx10Space, "Assumed (10-bit DPX without a log/linear transfer; Cineon log)"
	default:
		linearizeDisplay(l)
		l.Space, l.ColorSource = "Linear sRGB (assumed)", "Assumed (DPX without transfer; sRGB display encoding)"
	}
	return l, nil
}

func dpxTransferName(t int) string {
	switch t {
	case 1:
		return "printing density (log)"
	case 3:
		return "logarithmic"
	case 4:
		return "unspecified video"
	case 5:
		return "SMPTE 274M"
	case 6:
		return "Rec.709"
	case 7, 8:
		return "Rec.601"
	case 9:
		return "NTSC"
	case 10:
		return "PAL"
	case 13:
		return "sRGB"
	}
	return fmt.Sprintf("code %d", t)
}

func decodeCineon(b []byte, order binary.ByteOrder, limit, mw, mh int) (*linearImage, error) {
	if len(b) < 712 {
		return nil, errors.New("truncated Cineon header")
	}
	offset := int(order.Uint32(b[4:]))
	orientation, channels := int(b[192]), int(b[193])
	bits := int(b[198])
	w, h := int(order.Uint32(b[200:])), int(order.Uint32(b[204:]))
	interleave, packing := int(b[680]), int(b[681])
	eol := int(order.Uint32(b[684:]))
	if interleave != 0 {
		return nil, errors.New("only pixel-interleaved Cineon is supported")
	}
	if w <= 0 || h <= 0 || w > 200000 || h > 200000 {
		return nil, errors.New("invalid Cineon dimensions")
	}
	s := &scanLayout{order: order, w: w, h: h, bits: bits, alpha: -1, rgb: [3]int{0, 1, 2}}
	switch channels {
	case 1:
		s.ch, s.rgb = 1, [3]int{0, 0, 0}
	case 3:
		s.ch = 3
	case 4:
		s.ch, s.alpha = 4, 3
	default:
		return nil, fmt.Errorf("unsupported Cineon channel count %d", channels)
	}
	var sampleBytes func(int) int
	switch {
	case bits == 10 && (packing == 5 || packing == 6 || packing == 0):
		s.words10 = true
		s.shifts = []uint{22, 12, 2}
		if packing == 6 {
			s.shifts = []uint{20, 10, 0}
		}
		sampleBytes = func(n int) int { return (n + 2) / 3 * 4 }
	case bits == 10 && (packing == 3 || packing == 4):
		// One sample per 16-bit word, left or right justified.
		s.bits = 12
		s.shift12, s.mask12, s.max12 = 6, 0x3ff, 1023
		if packing == 4 {
			s.shift12 = 0
		}
		sampleBytes = func(n int) int { return n * 2 }
	case bits == 8:
		sampleBytes = func(n int) int { return n }
	case bits == 16:
		sampleBytes = func(n int) int { return n * 2 }
	default:
		return nil, fmt.Errorf("unsupported Cineon %d-bit packing %d", bits, packing)
	}
	var e error
	if s.rowBytes, e = pickRowBytes(sampleBytes, w, s.ch, h, eol, offset, len(b)); e != nil {
		return nil, e
	}
	s.data = b[offset:]
	switch orientation {
	case 1:
		s.flipY = true
	case 2:
		s.flipX = true
	case 3:
		s.flipX, s.flipY = true, true
	}
	l, e := s.decode(limit, mw, mh)
	if e != nil {
		return nil, e
	}
	l.Codec = fmt.Sprintf("Cineon %d-bit", bits)
	l.Space, l.ColorSource = adx10Space, "Cineon (printing density log)"
	return l, nil
}

func linearizeDisplay(l *linearImage) {
	var lut [4097]float32
	for i := range lut {
		v := float64(i) / 4096
		if v <= .04045 {
			lut[i] = float32(v / 12.92)
		} else {
			lut[i] = float32(math.Pow((v+.055)/1.055, 2.4))
		}
	}
	for i, v := range l.Data {
		if i%4 == 3 {
			continue
		}
		f := float64(v) * 4096
		if !(f > 0) {
			l.Data[i] = 0
			continue
		}
		if f >= 4096 {
			l.Data[i] = 1
			continue
		}
		j := int(f)
		t := float32(f - float64(j))
		l.Data[i] = lut[j] + (lut[j+1]-lut[j])*t
	}
}

// ACES ADX10 -> ACES2065-1, after ACEScsc.Academy.ADX10_to_ACES.ctl
// (aces-dev v1.3). Matrices are written for column vectors.
var adxCDDToCID = [3][3]float64{
	{0.75573, 0.22197, 0.02230},
	{0.05901, 0.96928, -0.02829},
	{0.16134, 0.07406, 0.76460},
}
var adxExpToAP0 = [3][3]float64{
	{0.72286, 0.12630, 0.15084},
	{0.11923, 0.76418, 0.11659},
	{0.01427, 0.08213, 0.90359},
}
var adxLogETable = [11][2]float64{
	{-0.190000000000000, -6.000000000000000},
	{0.010000000000000, -2.721718645000000},
	{0.028000000000000, -2.521718645000000},
	{0.054000000000000, -2.321718645000000},
	{0.095000000000000, -2.121718645000000},
	{0.145000000000000, -1.921718645000000},
	{0.220000000000000, -1.721718645000000},
	{0.300000000000000, -1.521718645000000},
	{0.400000000000000, -1.321718645000000},
	{0.500000000000000, -1.121718645000000},
	{0.600000000000000, -0.926545676714876},
}
var adxRefPoint = (7120.0-1520.0)/8000.0*(100.0/55.0) - math.Log10(0.18)

func adxCIDToLogE(cid float64) float64 {
	if cid > 0.6 {
		return (100.0/55.0)*cid - adxRefPoint
	}
	t := adxLogETable
	if cid <= t[0][0] {
		return t[0][1]
	}
	for i := 1; i < len(t); i++ {
		if cid <= t[i][0] {
			f := (cid - t[i-1][0]) / (t[i][0] - t[i-1][0])
			return t[i-1][1] + f*(t[i][1]-t[i-1][1])
		}
	}
	return t[len(t)-1][1]
}

const adxLUTMin, adxLUTMax, adxLUTSteps = -0.5, 2.5, 1 << 14

var adxOnce sync.Once
var adxExpLUT [adxLUTSteps + 1]float32

func initADX() {
	adxOnce.Do(func() {
		for i := range adxExpLUT {
			cid := adxLUTMin + (adxLUTMax-adxLUTMin)*float64(i)/adxLUTSteps
			adxExpLUT[i] = float32(math.Pow(10, adxCIDToLogE(cid)))
		}
	})
}

func adxExp(cid float64) float64 {
	f := (cid - adxLUTMin) / (adxLUTMax - adxLUTMin) * adxLUTSteps
	if !(f >= 0) || f >= adxLUTSteps {
		return math.Pow(10, adxCIDToLogE(cid))
	}
	i := int(f)
	t := float32(f - float64(i))
	return float64(adxExpLUT[i] + (adxExpLUT[i+1]-adxExpLUT[i])*t)
}

// adx10ToAP0 takes normalized 10-bit code values (code/1023). initADX must run first.
func adx10ToAP0(r, g, b float64) (float64, float64, float64) {
	cr, cg, cb := (r*1023-95)/500, (g*1023-95)/500, (b*1023-95)/500
	m := &adxCDDToCID
	ir := m[0][0]*cr + m[0][1]*cg + m[0][2]*cb
	ig := m[1][0]*cr + m[1][1]*cg + m[1][2]*cb
	ib := m[2][0]*cr + m[2][1]*cg + m[2][2]*cb
	er, eg, eb := adxExp(ir), adxExp(ig), adxExp(ib)
	n := &adxExpToAP0
	return n[0][0]*er + n[0][1]*eg + n[0][2]*eb, n[1][0]*er + n[1][1]*eg + n[1][2]*eb, n[2][0]*er + n[2][1]*eg + n[2][2]*eb
}
