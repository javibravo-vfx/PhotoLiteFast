package main

// Channel keys toggle the selected channel back to RGB, like a viewer solo.
func channelShortcut(k colorLook, key uintptr) (colorLook, bool) {
	var ch string
	switch key {
	case 'R', 'G', 'B', 'A':
		ch = string(rune(key))
	case 'C':
		ch = "RGB"
	default:
		return k, false
	}
	if k.Channel == ch {
		ch = "RGB"
	}
	k.Channel = ch
	return k, true
}
func resetSlider(k colorLook, i int) colorLook {
	switch i {
	case 0:
		k.EV = defaultLook.EV
	case 1:
		k.Gamma = defaultLook.Gamma
	case 2:
		k.Sat = defaultLook.Sat
	}
	return k
}

// The source rectangle includes a one-pixel filter gutter on internal edges.
// The logical tile owns only its core; adjacent cores share the same boundary.
type tileRegion struct{ x, y, w, h int }

func paddedTile(x, y, w, h, iw, ih int) tileRegion {
	l, t := max(0, x-1), max(0, y-1)
	r, b := min(iw, x+w+1), min(ih, y+h+1)
	return tileRegion{l, t, r - l, b - t}
}
func tilePixels(data []byte, iw int, r tileRegion) []byte {
	pitch := r.w * 4
	b := make([]byte, pitch*r.h)
	for j := 0; j < r.h; j++ {
		offset := ((r.y+j)*iw + r.x) * 4
		copy(b[j*pitch:(j+1)*pitch], data[offset:offset+pitch])
	}
	return b
}
