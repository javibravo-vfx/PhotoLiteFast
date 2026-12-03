package main

import "math"

// Restrict the first panorama viewer to full equirectangular environments.
// Allow small rounding differences without treating arbitrary EXRs as HDRIs.
func panoramaAspect(w,h int) bool {
	return w > 0 && h > 0 && math.Abs(float64(w)/float64(h)-2) <= .02
}

type panoramaVertex struct { X,Y,Z,U,V float32 }

// Inward-facing sphere, with duplicated seam vertices to wrap the texture.
// The camera starts looking at the midpoint of the lat-long image.
func panoramaMesh(cols,rows,textureH int) ([]panoramaVertex,[]uint16) {
	vertices := make([]panoramaVertex,0,(cols+1)*(rows+1))
	indices := make([]uint16,0,cols*rows*6)
	for y:=0;y<=rows;y++ {
		v:=float64(y)/float64(rows)
		lat:=(.5-v)*math.Pi
		// Keep sampling at the centers of the first and last texel rows.
		tv:=(.5+v*float64(textureH-1))/float64(textureH)
		for x:=0;x<=cols;x++ {
			u:=float64(x)/float64(cols)
			lon:=(u-.5)*2*math.Pi
			vertices=append(vertices,panoramaVertex{
				float32(math.Cos(lat)*math.Sin(lon)),float32(math.Sin(lat)),float32(-math.Cos(lat)*math.Cos(lon)),float32(u),float32(tv),
			})
		}
	}
	for y:=0;y<rows;y++ {
		for x:=0;x<cols;x++ {
			a:=uint16(y*(cols+1)+x); b:=a+1; c:=a+uint16(cols+1); d:=c+1
			indices=append(indices,a,c,b,b,c,d)
		}
	}
	return vertices,indices
}
func panoramaProjection(fov,aspect float64) [16]float32 {
	f:=1/math.Tan(fov*math.Pi/360)
	const near,far=.01,10.0
	return [16]float32{float32(f/aspect),0,0,0,0,float32(f),0,0,0,0,float32((far+near)/(near-far)),-1,0,0,float32(2*far*near/(near-far)),0}
}
func panoramaView(yaw,pitch float64) [16]float32 {
	y,p:=yaw*math.Pi/180,pitch*math.Pi/180
	cy,sy,cp,sp:=math.Cos(y),math.Sin(y),math.Cos(p),math.Sin(p)
	return [16]float32{float32(cy),float32(-sy*sp),float32(-sy*cp),0,0,float32(cp),float32(-sp),0,float32(sy),float32(cy*sp),float32(cy*cp),0,0,0,0,1}
}
func panoramaTextureWidth(sourceW, maxTexture int) int {
	w:=1
	for w <= sourceW/2 && w <= maxTexture/2 && w < 4096 {w*=2}
	return w
}
