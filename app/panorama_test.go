package main

import (
	"math"
	"testing"
)
func TestPanoramaAspect(t *testing.T) {
	if !panoramaAspect(8192,4096) || !panoramaAspect(4096,2047) || panoramaAspect(3980,2260) || panoramaAspect(0,0) {t.Fatal("aspect detection")}
}
func TestPanoramaMesh(t *testing.T) {
	v,i:=panoramaMesh(128,64,2048)
	if len(v)!=129*65 || len(i)!=128*64*6 {t.Fatal("mesh size")}
	for y:=0;y<=64;y++ {
		a,b:=v[y*129],v[y*129+128]
		if math.Abs(float64(a.X-b.X))>1e-5 || math.Abs(float64(a.Y-b.Y))>1e-5 || math.Abs(float64(a.Z-b.Z))>1e-5 || a.U!=0 || b.U!=1 {t.Fatal("seam")}
	}
	c:=v[32*129+64]
	if math.Abs(float64(c.Z+1))>1e-6 || c.U!=.5 || c.V!=.5 {t.Fatal("center")}
	for _,k:=range i {if int(k)>=len(v) {t.Fatal("invalid index")}}
}
func TestPanoramaCamera(t *testing.T) {
	v:=panoramaView(0,0)
	if v[0]!=1 || v[5]!=1 || v[10]!=1 || v[15]!=1 {t.Fatal(v)}
	v=panoramaView(90,0)
	if math.Abs(float64(v[0]))>1e-5 || math.Abs(float64(v[2]+1))>1e-5 {t.Fatal(v)}
	p:=panoramaProjection(90,2)
	if math.Abs(float64(p[0]-.5))>1e-5 || math.Abs(float64(p[5]-1))>1e-5 || p[11]!=-1 {t.Fatal(p)}
	if panoramaTextureWidth(8192,16384)!=4096 || panoramaTextureWidth(3000,4096)!=2048 || panoramaTextureWidth(4096,1024)!=1024 {t.Fatal("texture bounds")}
}

func TestPanoramaToolbarLayout(t *testing.T) {
	for w:=690;w<=2560;w+=5 {
		normal:=makeViewerLayout(w,true,false)
		pano:=makeViewerLayout(w,true,false,true)
		if normal.topH!=pano.topH || normal.panorama.w!=0 || pano.panorama.w<=0 {t.Fatalf("unexpected toolbar at %d",w)}
		if pano.panorama.x+pano.panorama.w>pano.display.x {t.Fatalf("panorama overlaps display at %d",w)}
		if pano.topH==44 && pano.panorama.x+pano.panorama.w>pano.sliders[0].x {t.Fatalf("panorama overlaps sliders at %d",w)}
	}
}
