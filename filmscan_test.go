package main

import (
	"encoding/binary"
	"math"
	"testing"
)

// Reference values from OpenColorIO's builtin ADX10_to_ACES2065-1.
func TestADX10MatchesOCIO(t *testing.T) {
	initADX()
	for _, c := range []struct{ in, want [3]float64 }{
		{[3]float64{445, 445, 445}, [3]float64{0.1799997, 0.1799998, 0.1799980}},
		{[3]float64{95, 95, 95}, [3]float64{0.0013013, 0.0013013, 0.0013013}},
		{[3]float64{685, 685, 685}, [3]float64{1.3427653, 1.3427662, 1.3427529}},
		{[3]float64{300, 500, 700}, [3]float64{0.2081605, 0.2894041, 0.7293145}},
		{[3]float64{1023, 800, 200}, [3]float64{9.9067535, 5.0080185, 0.6469446}},
		{[3]float64{0, 0, 0}, [3]float64{1e-6, 1e-6, 1e-6}},
		{[3]float64{200, 210, 190}, [3]float64{0.0182345, 0.0194516, 0.0167286}},
	} {
		r, g, b := adx10ToAP0(c.in[0]/1023, c.in[1]/1023, c.in[2]/1023)
		for i, v := range []float64{r, g, b} {
			if math.Abs(v-c.want[i]) > 1e-4*math.Max(1, c.want[i])+2e-7 {
				t.Fatalf("%v channel %d: got %g want %g", c.in, i, v, c.want[i])
			}
		}
	}
}

func dpxFile(order binary.ByteOrder, w, h int, descriptor, transfer, bits, packing, orientation int, data []byte) []byte {
	const off = 2048
	b := make([]byte, off+len(data))
	if order == binary.BigEndian {
		copy(b, "SDPX")
	} else {
		copy(b, "XPDS")
	}
	order.PutUint32(b[4:], off)
	order.PutUint16(b[768:], uint16(orientation))
	order.PutUint16(b[770:], 1)
	order.PutUint32(b[772:], uint32(w))
	order.PutUint32(b[776:], uint32(h))
	b[780+20], b[780+21], b[780+23] = byte(descriptor), byte(transfer), byte(bits)
	order.PutUint16(b[780+24:], uint16(packing))
	order.PutUint32(b[780+28:], off)
	copy(b[off:], data)
	return b
}

func words10(order binary.ByteOrder, shifts [3]uint, samples ...int) []byte {
	out := []byte{}
	for i := 0; i < len(samples); i += 3 {
		var v uint32
		for k := 0; k < 3 && i+k < len(samples); k++ {
			v |= uint32(samples[i+k]) << shifts[k]
		}
		var w [4]byte
		order.PutUint32(w[:], v)
		out = append(out, w[:]...)
	}
	return out
}

func near(a float32, b float64) bool { return math.Abs(float64(a)-b) < 1e-5 }

func TestDPX10BitMethodA(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		// 2x2 RGB, top row (100,200,300)(400,500,600), bottom (700,800,900)(1023,0,445)
		d := words10(order, [3]uint{22, 12, 2}, 100, 200, 300, 400, 500, 600, 700, 800, 900, 1023, 0, 445)
		l, e := decodeFilmScan(dpxFile(order, 2, 2, 50, 1, 10, 1, 0, d), 0, 0, 0)
		if e != nil {
			t.Fatal(e)
		}
		if l.Space != adx10Space || l.W != 2 || l.H != 2 || l.HasAlpha {
			t.Fatalf("%+v", l)
		}
		want := []float64{100, 200, 300, 400, 500, 600, 700, 800, 900, 1023, 0, 445}
		for p := 0; p < 4; p++ {
			for c := 0; c < 3; c++ {
				if !near(l.Data[p*4+c], want[p*3+c]/1023) {
					t.Fatalf("%v pixel %d ch %d = %v", order, p, c, l.Data[p*4+c]*1023)
				}
			}
			if l.Data[p*4+3] != 1 {
				t.Fatal("alpha")
			}
		}
	}
}

func TestDPXMethodBAndOrientation(t *testing.T) {
	order := binary.BigEndian
	d := words10(order, [3]uint{20, 10, 0}, 10, 20, 30, 40, 50, 60)
	l, e := decodeFilmScan(dpxFile(order, 1, 2, 50, 3, 10, 2, 2, d), 0, 0, 0) // bottom-to-top
	if e != nil {
		t.Fatal(e)
	}
	if !near(l.Data[0], 40.0/1023) || !near(l.Data[4], 10.0/1023) {
		t.Fatalf("orientation/method B: %v", l.Data)
	}
}

func TestDPX16BitRGBALinear(t *testing.T) {
	order := binary.LittleEndian
	d := make([]byte, 8)
	for i, v := range []uint16{65535, 32768, 0, 16384} {
		order.PutUint16(d[i*2:], v)
	}
	l, e := decodeFilmScan(dpxFile(order, 1, 1, 51, 2, 16, 0, 0, d), 0, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	if !l.HasAlpha || l.Space != "Linear sRGB (assumed)" || !near(l.Data[0], 1) || !near(l.Data[3], 16384.0/65535) {
		t.Fatalf("%+v %v", l, l.Data)
	}
}

func TestDPX8BitPaddedRowsVideo(t *testing.T) {
	// 1x2 RGB 8-bit: each 3-byte row padded to 4 bytes.
	d := []byte{255, 0, 0, 0, 0, 255, 0, 0}
	l, e := decodeFilmScan(dpxFile(binary.BigEndian, 1, 2, 50, 6, 8, 0, 0, d), 0, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	if !near(l.Data[0], 1) || !near(l.Data[4+1], 1) || l.Data[4] != 0 {
		t.Fatalf("%v", l.Data)
	}
}

func TestDPXUndeclaredTransferAssumesLog(t *testing.T) {
	d := words10(binary.BigEndian, [3]uint{22, 12, 2}, 445, 445, 445)
	l, e := decodeFilmScan(dpxFile(binary.BigEndian, 1, 1, 50, 0, 10, 1, 0, d), 0, 0, 0)
	if e != nil || l.Space != adx10Space {
		t.Fatal(e, l)
	}
}

func TestDPXTruncatedRejected(t *testing.T) {
	d := words10(binary.BigEndian, [3]uint{22, 12, 2}, 1, 2, 3)
	if _, e := decodeFilmScan(dpxFile(binary.BigEndian, 4, 4, 50, 1, 10, 1, 0, d), 0, 0, 0); e == nil {
		t.Fatal("expected error")
	}
	if _, e := decodeFilmScan([]byte("SDPX"), 0, 0, 0); e == nil {
		t.Fatal("expected error")
	}
}

func TestCineon10Bit(t *testing.T) {
	order := binary.BigEndian
	const off = 1024
	d := words10(order, [3]uint{22, 12, 2}, 445, 500, 600, 95, 685, 1023)
	b := make([]byte, off+len(d))
	order.PutUint32(b, 0x802A5FD7)
	order.PutUint32(b[4:], off)
	b[192], b[193] = 0, 3
	b[198] = 10
	order.PutUint32(b[200:], 2)
	order.PutUint32(b[204:], 1)
	b[680], b[681] = 0, 5
	copy(b[off:], d)
	l, e := decodeFilmScan(b, 0, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	if l.Space != adx10Space || !near(l.Data[0], 445.0/1023) || !near(l.Data[6], 1) {
		t.Fatalf("%+v %v", l, l.Data)
	}
}

func TestFilmScanDownscale(t *testing.T) {
	samples := make([]int, 8*8*3)
	for i := range samples {
		samples[i] = i % 1024
	}
	d := words10(binary.BigEndian, [3]uint{22, 12, 2}, samples...)
	l, e := decodeFilmScan(dpxFile(binary.BigEndian, 8, 8, 50, 1, 10, 1, 0, d), 4, 0, 0)
	if e != nil || l.W != 4 || l.H != 4 || l.OW != 8 {
		t.Fatal(e, l)
	}
}

func TestFilmScanExtensions(t *testing.T) {
	for _, p := range []string{"a.dpx", "A.DPX", "b.cin"} {
		if !isFilmScan(p) || !isHDR(p) {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"a.exr", "a.png", "a.dpx.tmp"} {
		if isFilmScan(p) {
			t.Fatal(p)
		}
	}
	if formatLookIndex("a.dpx") != 2 || formatLookIndex("a.exr") != 1 || formatLookIndex("a.hdr") != 0 {
		t.Fatal("look index")
	}
	if displayViewForPath("a.dpx", "Auto") != "ACES Rec.709" || displayViewForPath("a.png", "Auto") != "sRGB" {
		t.Fatal("view")
	}
}

func TestDisplayLinearADX(t *testing.T) {
	l := &linearImage{W: 1, H: 1, Data: []float32{445.0 / 1023, 445.0 / 1023, 445.0 / 1023, 1}, Space: adx10Space}
	raw := displayLinear(l, colorLook{Input: "Auto", View: "Raw", Channel: "RGB", Gamma: 100, Sat: 100})
	if raw[0] != byteClamp(445.0/1023) {
		t.Fatalf("raw view should show code values: %v", raw)
	}
	aces := displayLinear(l, colorLook{Input: "Auto", View: "ACES Rec.709", Channel: "RGB", Gamma: 100, Sat: 100})
	ref := displayLinear(&linearImage{W: 1, H: 1, Data: []float32{.18, .18, .18, 1}, Space: "ACES2065-1"}, colorLook{Input: "Auto", View: "ACES Rec.709", Channel: "RGB", Gamma: 100, Sat: 100})
	for i := 0; i < 3; i++ {
		if d := int(aces[i]) - int(ref[i]); d < -1 || d > 1 {
			t.Fatalf("ADX10 mid gray should match AP0 0.18: %v vs %v", aces, ref)
		}
	}
	// Manual Input keeps working on the same pixels.
	lin := displayLinear(l, colorLook{Input: "Linear sRGB", View: "sRGB", Channel: "RGB", Gamma: 100, Sat: 100})
	if lin[0] != byteClamp(srgb(445.0/1023)) {
		t.Fatalf("manual input: %v", lin)
	}
}
