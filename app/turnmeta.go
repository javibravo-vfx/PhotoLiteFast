package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"os"
)

var errTurnMeta = errors.New("cannot safely preserve this file's metadata; use Export instead")

// EXIF orientations include four mirrored states. Compose in display space.
func composeTurn(o, t int) int {
	if t&4 != 0 {
		o = [9]int{0, 2, 1, 4, 3, 6, 5, 8, 7}[o]
	}
	for i := 0; i < t&3; i++ {
		o = [9]int{0, 6, 7, 8, 5, 2, 3, 4, 1}[o]
	}
	return o
}
func rotateExif(b []byte, t int) ([]byte, error) {
	if len(b) < 8 {
		return nil, errTurnMeta
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil, errTurnMeta
	}
	if order.Uint16(b[2:]) != 42 {
		return nil, errTurnMeta
	}
	off := int(order.Uint32(b[4:]))
	if off < 8 || off+2 > len(b) {
		return nil, errTurnMeta
	}
	n := int(order.Uint16(b[off:]))
	first := off + 2
	end := first + 12*n
	if end+4 > len(b) {
		return nil, errTurnMeta
	}
	insert := end
	for i := first; i < end; i += 12 {
		tag := order.Uint16(b[i:])
		if tag > 274 && insert == end {
			insert = i
		}
		if tag != 274 {
			continue
		}
		if order.Uint16(b[i+2:]) != 3 || order.Uint32(b[i+4:]) != 1 {
			return nil, errTurnMeta
		}
		o := int(order.Uint16(b[i+8:]))
		if o < 1 || o > 8 {
			return nil, errTurnMeta
		}
		order.PutUint16(b[i+8:], uint16(composeTurn(o, t)))
		return b, nil
	}
	// Append a replacement IFD0 so all original TIFF offsets remain valid.
	if len(b)%2 != 0 {
		b = append(b, 0)
	}
	order.PutUint32(b[4:], uint32(len(b)))
	var count [2]byte
	order.PutUint16(count[:], uint16(n+1))
	var entry [12]byte
	order.PutUint16(entry[:], 274)
	order.PutUint16(entry[2:], 3)
	order.PutUint32(entry[4:], 1)
	order.PutUint16(entry[8:], uint16(composeTurn(1, t)))
	b = append(b, count[:]...)
	b = append(b, b[first:insert]...)
	b = append(b, entry[:]...)
	b = append(b, b[insert:end+4]...)
	return b, nil
}
func saveJPEGTurn(path string, out io.Writer, t int) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	var h [4]byte
	if _, e = io.ReadFull(f, h[:2]); e != nil || h[0] != 255 || h[1] != 216 {
		return errTurnMeta
	}
	var headers bytes.Buffer
	headers.Write(h[:2])
	found := false
	for {
		if _, e = io.ReadFull(f, h[:2]); e != nil || h[0] != 255 {
			return errTurnMeta
		}
		if h[1] == 0xda {
			break
		}
		if h[1] == 0xd9 || h[1] == 255 || headers.Len() > 64<<20 {
			return errTurnMeta
		}
		if _, e = io.ReadFull(f, h[2:]); e != nil {
			return e
		}
		n := int(binary.BigEndian.Uint16(h[2:])) - 2
		if n < 0 {
			return errTurnMeta
		}
		data := make([]byte, n)
		if _, e = io.ReadFull(f, data); e != nil {
			return e
		}
		if h[1] == 0xe1 && bytes.HasPrefix(data, []byte("Exif\x00\x00")) {
			if found {
				return errTurnMeta
			}
			found = true
			b, err := rotateExif(data[6:], t)
			if err != nil || len(b) > 65527 {
				return errTurnMeta
			}
			data = append(data[:6], b...)
			binary.BigEndian.PutUint16(h[2:], uint16(len(data)+2))
		}
		headers.Write(h[:])
		headers.Write(data)
	}
	if !found {
		// Insert after SOI, before any XMP APP1, without touching compressed scans.
		b := []byte{255, 225, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 18, 1, 3, 0, 1, 0, 0, 0, byte(composeTurn(1, t)), 0, 0, 0, 0, 0, 0, 0}
		if _, e = out.Write(headers.Next(2)); e != nil {
			return e
		}
		if _, e = out.Write(b); e != nil {
			return e
		}
	}
	headers.Write(h[:2])
	if _, e = headers.WriteTo(out); e != nil {
		return e
	}
	_, e = io.Copy(out, f)
	return e
}

// Insert the original non-pixel chunks immediately after the new PNG IHDR.
type pngMetaWriter struct {
	out  io.Writer
	left int
	meta []byte
}

func (w *pngMetaWriter) Write(p []byte) (int, error) {
	n := 0
	if w.left > 0 {
		k := min(w.left, len(p))
		var e error
		n, e = w.out.Write(p[:k])
		if e != nil {
			return n, e
		}
		w.left -= n
		p = p[n:]
		if w.left == 0 {
			if _, e = w.out.Write(w.meta); e != nil {
				return n, e
			}
		}
	}
	if len(p) == 0 {
		return n, nil
	}
	k, e := w.out.Write(p)
	return n + k, e
}
func pngTurnMetadata(f *os.File, t int) ([]byte, error) {
	var meta bytes.Buffer
	for {
		var h [8]byte
		if _, e := io.ReadFull(f, h[:]); e != nil {
			return nil, e
		}
		n := int(binary.BigEndian.Uint32(h[:4]))
		name := string(h[4:])
		switch name {
		case "IEND":
			return meta.Bytes(), nil
		case "IHDR", "PLTE", "IDAT", "tRNS":
			if _, e := f.Seek(int64(n)+4, io.SeekCurrent); e != nil {
				return nil, e
			}
			continue
		case "iCCP", "gAMA", "cHRM", "sRGB", "eXIf", "tEXt", "iTXt", "zTXt", "pHYs", "tIME", "cICP", "mDCV", "cLLI":
		default:
			if h[7]&32 == 0 || h[4]&32 == 0 {
				return nil, errTurnMeta
			}
		}
		if n+meta.Len() > 64<<20 {
			return nil, errTurnMeta
		}
		b := make([]byte, n+4)
		if _, e := io.ReadFull(f, b); e != nil {
			return nil, e
		}
		sum := func() uint32 { return crc32.Update(crc32.ChecksumIEEE(h[4:]), crc32.IEEETable, b[:n]) }
		if sum() != binary.BigEndian.Uint32(b[n:]) {
			return nil, errTurnMeta
		}
		if name == "eXIf" && tiffOrientation(b[:n]) != 1 {
			return nil, errTurnMeta
		}
		if name == "pHYs" && n == 9 && t&1 != 0 {
			for i := 0; i < 4; i++ {
				b[i], b[i+4] = b[i+4], b[i]
			}
			binary.BigEndian.PutUint32(b[n:], sum())
		}
		meta.Write(h[:])
		meta.Write(b)
	}
}

func exifState(o int) int {
	if o < 1 || o > 8 {
		return 0
	}
	return [9]int{0, 0, 4, 2, 6, 7, 1, 5, 3}[o]
}
