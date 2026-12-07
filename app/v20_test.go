package main

import "testing"

func TestChannelShortcutV20(t *testing.T) {
	k := defaultLook
	k.EV = 10
	k.View = "ACES Rec.709"
	for _, ch := range []uintptr{'R', 'G', 'B', 'A'} {
		a, ok := channelShortcut(k, ch)
		if !ok || a.Channel != string(rune(ch)) || a.EV != k.EV || a.View != k.View {
			t.Fatal(a)
		}
		b, _ := channelShortcut(a, ch)
		if b != k {
			t.Fatal(b)
		}
		b, _ = channelShortcut(a, 'C')
		if b != k {
			t.Fatal(b)
		}
	}
	if _, ok := channelShortcut(k, 'X'); ok {
		t.Fatal("unrelated key")
	}
}
func TestResetOneSlider(t *testing.T) {
	k := defaultLook
	k.EV = 20
	k.Gamma = 180
	k.Sat = 40
	k.Channel = "G"
	a := resetSlider(k, 0)
	if a.EV != 0 || a.Gamma != 180 || a.Sat != 40 || a.Channel != "G" {
		t.Fatal(a)
	}
	a = resetSlider(k, 1)
	if a.EV != 20 || a.Gamma != 100 || a.Sat != 40 {
		t.Fatal(a)
	}
	a = resetSlider(k, 2)
	if a.EV != 20 || a.Gamma != 180 || a.Sat != 100 {
		t.Fatal(a)
	}
}
func TestTileGutterAndPitch(t *testing.T) {
	iw, ih := 7, 5
	data := make([]byte, iw*ih*4)
	for i := range data {
		data[i] = byte(i)
	}
	for _, r := range []tileRegion{paddedTile(0, 0, 3, 3, iw, ih), paddedTile(3, 0, 3, 3, iw, ih), paddedTile(6, 3, 1, 2, iw, ih)} {
		b := tilePixels(data, iw, r)
		if len(b) != r.w*r.h*4 {
			t.Fatal(r)
		}
		for y := 0; y < r.h; y++ {
			for x := 0; x < r.w*4; x++ {
				if b[y*r.w*4+x] != data[((r.y+y)*iw+r.x)*4+x] {
					t.Fatal(r, y, x)
				}
			}
		}
	}
	a := paddedTile(0, 0, 3, 3, iw, ih)
	b := paddedTile(3, 0, 3, 3, iw, ih)
	if a.x+a.w-b.x != 2 {
		t.Fatal(a, b)
	}
}
