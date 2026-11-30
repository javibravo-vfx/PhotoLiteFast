package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"os"
)

// Recover the largest valid embedded JPEG without installing a codec. No RAW demosaic.
func rawPreview(path string) (image.Image, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 128<<20))
	if e != nil {
		return nil, e
	}
	bestAt, bestArea := -1, 0
	for at, n := 0, 0; at < len(b) && n < 4096; n++ {
		j := bytes.Index(b[at:], []byte{255, 216, 255})
		if j < 0 {
			break
		}
		j += at
		at = j + 3
		c, e := jpeg.DecodeConfig(bytes.NewReader(b[j:]))
		if e != nil || c.Width < 64 || c.Height < 64 || int64(c.Width)*int64(c.Height) > 100000000 {
			continue
		}
		area := c.Width * c.Height
		if area > bestArea {
			bestAt, bestArea = j, area
		}
	}
	if bestAt < 0 {
		return nil, errors.New("no embedded JPEG preview")
	}
	im, e := jpeg.Decode(bytes.NewReader(b[bestAt:]))
	if e != nil {
		return nil, e
	}
	orientation := jpegOrientation(b[bestAt:])
	if orientation == 1 {
		orientation = tiffOrientation(b)
	}
	return orientImage(im, orientation), nil
}
func tiffOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	off := int(order.Uint32(b[4:8]))
	if off < 0 || off+2 > len(b) {
		return 1
	}
	n := int(order.Uint16(b[off:]))
	off += 2
	for j := 0; j < n && off+12 <= len(b); j, off = j+1, off+12 {
		if order.Uint16(b[off:]) == 274 && order.Uint16(b[off+2:]) == 3 && order.Uint32(b[off+4:]) == 1 {
			v := int(order.Uint16(b[off+8:]))
			if v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 1
}
func jpegOrientation(b []byte) int {
	for i := 2; i+4 < len(b) && b[i] == 255; {
		m := b[i+1]
		if m == 0xda || m == 0xd9 {
			break
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if n < 2 || i+2+n > len(b) {
			break
		}
		if m == 0xe1 && n >= 8 && string(b[i+4:i+10]) == "Exif\x00\x00" {
			return tiffOrientation(b[i+10 : i+2+n])
		}
		i += 2 + n
	}
	return 1
}
func orientImage(im image.Image, o int) image.Image {
	if o < 2 || o > 8 {
		return im
	}
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			sx, sy := x, y
			switch o {
			case 2:
				sx = w - 1 - x
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sy = h - 1 - y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			out.Set(x, y, im.At(b.Min.X+sx, b.Min.Y+sy))
		}
	}
	return out
}
