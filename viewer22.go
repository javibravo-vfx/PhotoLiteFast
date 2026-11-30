package main

// Shared compact chrome. HDR adds only its contextual controls. All units are DIP.
type viewerLayout struct {
	hdrLayout
	topH, bottomH  int
	filename hdrBox
	pixelInline    bool
	pixelX, pixelW int
}

func makeViewerLayout(w int, hdr, inspector bool) viewerLayout {
	w = max(690, w)
	v := viewerLayout{topH: 44, bottomH: 34}
	l := &v.hdrLayout
	l.open = hdrBox{8, 8, 28, 28}
	l.channel = hdrBox{44, 8, 113, 28}
	x := 165
	if hdr {
		l.layer = hdrBox{x, 8, 124, 28}
		x += 132
	}
	l.review = hdrBox{x, 8, 29, 28}
	x += 35
	l.inspect = hdrBox{x, 8, 29, 28}
	x += 35
	if hdr {
		l.reset = hdrBox{x, 8, 29, 28}
		x += 37
	}
	l.full = hdrBox{w - 37, 8, 29, 28}
	if hdr {
		l.display = hdrBox{w - 237, 8, 192, 28}
		left, right := x+10, l.display.x-16
		y := 2
		if right-left < 420 {
			v.topH = 76
			left = 12
			right = w - 12
			y = 41
		}
		gap := 24
		sw := min(170, (right-left-2*gap)/3)
		start := left + (right-left-3*sw-2*gap)/2
		for i := range l.sliders {
			l.sliders[i] = hdrBox{start + i*(sw+gap), y, sw, 34}
		}
	}
	// Keep the filename centered on the whole window, never in the
	// asymmetric gap between buttons. SDR can reuse its existing toolbar.
	// HDR needs a thin dedicated row above the color controls.
	if hdr {
		const titleH = 22
		v.filename = hdrBox{12, 0, w-24, titleH}
		v.topH += titleH
		for _, b := range []*hdrBox{&l.open, &l.channel, &l.layer, &l.review, &l.inspect, &l.reset, &l.full, &l.display, &l.sliders[0], &l.sliders[1], &l.sliders[2]} {
			b.y += titleH
		}
	} else {
		left := max(l.inspect.x+l.inspect.w+12, w-l.full.x+12)
		v.filename = hdrBox{left, 0, w-2*left, v.topH}
	}
	// Navigation always at right of metadata, before HDR input controls.
	end := w - 8
	if hdr {
		l.source = hdrBox{end - 78, 4, 78, 26}
		end -= 84
		l.input = hdrBox{end - 196, 4, 196, 26}
		end -= 204
	}
	l.next = hdrBox{end - 27, 4, 27, 26}
	end -= 28
	l.count = hdrBox{end - 56, 4, 56, 26}
	end -= 57
	l.previous = hdrBox{end - 27, 4, 27, 26}
	end -= 35
	l.meta = hdrBox{10, 0, end - 10, 34}
	if inspector {
		if end >= (func() int {
			if hdr {
				return 930
			}
			return 820
		})() {
			v.pixelInline = true
			v.pixelW = min(610, end-330)
			v.pixelX = end - v.pixelW
			l.meta.w = v.pixelX - 20
		} else {
			v.bottomH += 26
			v.pixelW = w
			for _, b := range []*hdrBox{&l.meta, &l.previous, &l.count, &l.next, &l.input, &l.source} {
				b.y += 26
			}
		}
	}
	return v
}

// Review workspace has an unobscured canvas between docked side panels.
func reviewViewport(w, h int, review bool) hdrBox {
	if !review {
		return hdrBox{0, 0, w, h}
	}
	return hdrBox{48, 0, max(1, w-48-184), h}
}
func sampleBGRA(data []byte, w, h, ow, oh int, x, y float64) pixelReadout {
	if w <= 0 || h <= 0 || ow <= 0 || oh <= 0 || !(x >= 0 && x < 1 && y >= 0 && y < 1) {
		return pixelReadout{}
	}
	i := (int(y*float64(h))*w + int(x*float64(w))) * 4
	if i < 0 || i+4 > len(data) {
		return pixelReadout{}
	}
	a := float32(data[i+3])
	p := pixelReadout{Valid: true, Preview: w != ow || h != oh, X: int(x * float64(ow)), Y: int(y * float64(oh))}
	p.RGBA[3] = a / 255
	if a > 0 {
		for c := 0; c < 3; c++ {
			p.RGBA[c] = float32(data[i+2-c]) / a
			if p.RGBA[c] > 1 {
				p.RGBA[c] = 1
			}
		}
	}
	return p
}
func soloBGRA(data []byte, channel string) []byte {
	c := -1
	switch channel {
	case "R":
		c = 2
	case "G":
		c = 1
	case "B":
		c = 0
	case "A":
		c = 3
	}
	if c < 0 {
		return data
	}
	b := make([]byte, len(data))
	for i := 0; i+3 < len(data); i += 4 {
		v := data[i+c]
		if c != 3 {
			a := int(data[i+3])
			if a > 0 {
				v = byte(min(255, (int(v)*255+a/2)/a))
			} else {
				v = 0
			}
		}
		b[i], b[i+1], b[i+2], b[i+3] = v, v, v, 255
	}
	return b
}
