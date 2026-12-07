//go:build windows

package main

import (
	"image"
	"testing"
)
func TestCropExportPixels(t *testing.T) {
	p:=&pixels{w:4,h:3,origW:4,origH:3,data:make([]byte,48)}
	for i:=0;i<12;i++ {p.data[i*4]=byte(i);p.data[i*4+3]=255}
	out:=cropExportPixels(p,image.Rect(1,1,3,3),false)
	if out==nil || out.w!=2 || out.h!=2 || out.data[0]!=5 || out.data[4]!=6 || out.data[8]!=9 || out.data[12]!=10 { t.Fatal(out) }
	if p.data[0]!=0 || p.w!=4 { t.Fatal("original modified") }
}
