package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"testing"
)

func tgaHeader(kind, w, h, depth, desc int) []byte {
	b := make([]byte, 18)
	b[2] = byte(kind)
	binary.LittleEndian.PutUint16(b[12:], uint16(w))
	binary.LittleEndian.PutUint16(b[14:], uint16(h))
	b[16], b[17] = byte(depth), byte(desc)
	return b
}

func TestTGABottomUpBGR(t *testing.T) {
	// 1x2, stored bottom row first: bottom red, top blue.
	b := append(tgaHeader(2, 1, 2, 24, 0), 0, 0, 255, 255, 0, 0)
	img, e := decodeTGA(b)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(img.Pix, []byte{0, 0, 255, 255, 255, 0, 0, 255}) {
		t.Fatalf("%v", img.Pix)
	}
}

func TestTGARLEAlphaAndEmptyAlpha(t *testing.T) {
	// 3x1 top-down 32-bit RLE: run of 2 + literal of 1.
	b := append(tgaHeader(10, 3, 1, 32, 0x28), 0x81, 10, 20, 30, 128, 0x00, 1, 2, 3, 0)
	img, e := decodeTGA(b)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(img.Pix, []byte{30, 20, 10, 128, 30, 20, 10, 128, 3, 2, 1, 0}) {
		t.Fatalf("%v", img.Pix)
	}
	// Declared alpha that is all zero: shown opaque.
	b = append(tgaHeader(2, 1, 1, 32, 0x28), 1, 2, 3, 0)
	img, _ = decodeTGA(b)
	if img.Pix[3] != 255 {
		t.Fatal("empty alpha should be opaque")
	}
	// 32-bit without alpha bits: opaque.
	b = append(tgaHeader(2, 1, 1, 32, 0x20), 1, 2, 3, 7)
	img, _ = decodeTGA(b)
	if img.Pix[3] != 255 {
		t.Fatal("no alpha bits should be opaque")
	}
}

func TestTGAColorMapAnd16Bit(t *testing.T) {
	b := tgaHeader(1, 2, 1, 8, 0x20)
	b[1] = 1
	binary.LittleEndian.PutUint16(b[5:], 2)
	b[7] = 24
	b = append(b, 0, 0, 255, 0, 255, 0) // palette: red, green
	b = append(b, 1, 0)
	img, e := decodeTGA(b)
	if e != nil || !bytes.Equal(img.Pix, []byte{0, 255, 0, 255, 255, 0, 0, 255}) {
		t.Fatal(e, img)
	}
	b = append(tgaHeader(2, 1, 1, 16, 0x20), 0x00, 0x7c) // pure red, 5-5-5
	img, e = decodeTGA(b)
	if e != nil || !bytes.Equal(img.Pix, []byte{255, 0, 0, 255}) {
		t.Fatal(e, img.Pix)
	}
}

func TestTGARejectsBadInput(t *testing.T) {
	for _, b := range [][]byte{nil, tgaHeader(2, 0, 1, 24, 0), tgaHeader(2, 4, 4, 24, 0), tgaHeader(7, 1, 1, 24, 0), append(tgaHeader(10, 4, 4, 24, 0), 0x85)} {
		if _, e := decodeTGA(b); e == nil {
			t.Fatalf("expected error for %v", b)
		}
	}
}

func psdFile(channels, w, h, depth, mode, layerCount int, compression uint16, planes [][]byte) []byte {
	be := binary.BigEndian
	var b bytes.Buffer
	b.WriteString("8BPS")
	binary.Write(&b, be, uint16(1))
	b.Write(make([]byte, 6))
	binary.Write(&b, be, uint16(channels))
	binary.Write(&b, be, uint32(h))
	binary.Write(&b, be, uint32(w))
	binary.Write(&b, be, uint16(depth))
	binary.Write(&b, be, uint16(mode))
	binary.Write(&b, be, uint32(0)) // color mode data
	binary.Write(&b, be, uint32(0)) // resources
	if layerCount == 0 {
		binary.Write(&b, be, uint32(0))
	} else {
		binary.Write(&b, be, uint32(10))
		binary.Write(&b, be, uint32(2))
		binary.Write(&b, be, int16(layerCount))
		b.Write(make([]byte, 4))
	}
	binary.Write(&b, be, compression)
	for _, p := range planes {
		b.Write(p)
	}
	return b.Bytes()
}

func TestPSDMergedTransparency(t *testing.T) {
	planes := [][]byte{{255, 0}, {0, 255}, {0, 0}, {255, 64}}
	img, e := decodePSDComposite(bytes.NewReader(psdFile(4, 2, 1, 8, 3, -1, 0, planes)))
	if e != nil || !bytes.Equal(img.Pix, []byte{255, 0, 0, 255, 0, 255, 0, 64}) {
		t.Fatal(e, img)
	}
	// Same channels with a positive layer count: extra channel is not transparency.
	img, _ = decodePSDComposite(bytes.NewReader(psdFile(4, 2, 1, 8, 3, 1, 0, planes)))
	if img.Pix[7] != 255 {
		t.Fatal("positive layer count must stay opaque")
	}
}

func TestPSD16BitRLE(t *testing.T) {
	// 2x1 grayscale 16-bit, RLE: one run of 4 bytes 0x80 -> two samples 0x8080.
	be := binary.BigEndian
	counts := make([]byte, 2)
	be.PutUint16(counts, 2)
	data := append(counts, 0xfd, 0x80) // -3 => repeat 4 times
	img, e := decodePSDComposite(bytes.NewReader(psdFile(1, 2, 1, 16, 1, 0, 1, [][]byte{data})))
	if e != nil || !bytes.Equal(img.Pix, []byte{128, 128, 128, 255, 128, 128, 128, 255}) {
		t.Fatal(e, img)
	}
}

func TestPSDRejectsUnsupported(t *testing.T) {
	if _, e := decodePSDComposite(bytes.NewReader(psdFile(4, 1, 1, 8, 4, 0, 0, [][]byte{{0}, {0}, {0}, {0}}))); e == nil {
		t.Fatal("CMYK should be unsupported")
	}
	if _, e := decodePSDComposite(bytes.NewReader([]byte("8BPX"))); e == nil {
		t.Fatal("bad magic")
	}
}

func TestScaledBGRAPremultipliedAverage(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	copy(src.Pix, []byte{255, 0, 0, 255, 0, 0, 255, 0})
	out := scaledBGRA(src, 1, 1)
	// Transparent blue must not bleed into the average.
	if !bytes.Equal(out, []byte{0, 0, 128, 128}) {
		t.Fatalf("%v", out)
	}
	full := scaledBGRA(src, 2, 1)
	if !bytes.Equal(full, []byte{0, 0, 255, 255, 0, 0, 0, 0}) {
		t.Fatalf("%v", full)
	}
}

func TestOwnSDRExtensions(t *testing.T) {
	for _, p := range []string{"a.tga", "a.TGA", "a.psd", "a.psb"} {
		if !isOwnSDR(p) || isHDR(p) {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"a.png", "a.dds", "a.dpx"} {
		if isOwnSDR(p) {
			t.Fatal(p)
		}
	}
}
