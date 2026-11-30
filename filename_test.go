package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestViewerFilenameLayout(t *testing.T) {
	for w:=690;w<=3840;w++ {
		for _,hdr:=range []bool{false,true} {
			l:=makeViewerLayout(w,hdr,false)
			shifted:=withWindowCaption(l,23)
			b:=centeredCaptionBox(w,23,120,150)
			if 2*b.x+b.w!=w || b.w<=0 || b.h!=23 {
				t.Fatalf("not centered: %d %v %#v",w,hdr,b)
			}
			if shifted.topH!=l.topH+23 || shifted.open.y!=l.open.y+23 || shifted.bottomH!=l.bottomH {
				t.Fatal("caption displaced other chrome")
			}
			if withWindowCaption(l,0)!=l { t.Fatal("native fallback changed geometry") }
			if !hdr && l.topH!=44 { t.Fatal("SDR toolbar grew") }
			if hdr && l.topH!=44 && l.topH!=76 { t.Fatal("HDR toolbar grew") }
		}
	}
}

func TestFitViewerFilename(t *testing.T) {
	measure:=utf8.RuneCountInString
	for _,name:=range []string{
		"shot_0030_comp_v012.1048.exr",
		"référence_東京_verylongname_0012.PNG",
		"sky.hdr",
		"image&reference.jpeg",
		"without_extension",
	} {
		if got:=fitViewerFilename(name,100,measure);got!=name { t.Fatal(name,got) }
		for w:=1;w<measure(name);w++ {
			got:=fitViewerFilename(name,w,measure)
			if !utf8.ValidString(got)||measure(got)>w { t.Fatal(name,w,got) }
			if w>=8 && strings.Contains(name,".") && !strings.HasSuffix(got,name[strings.LastIndex(name,"."):]) { t.Fatal("extension lost",name,w,got) }
		}
	}
	got:=fitViewerFilename("shot_0030_comp_v012.1048.exr",18,measure)
	if !strings.HasSuffix(got,"1048.exr") || !strings.Contains(got,"…") { t.Fatal(got) }
	if fitViewerFilename("x.exr",0,measure)!="" { t.Fatal("zero width") }
}
