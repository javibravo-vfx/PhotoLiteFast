//go:build windows

package main

import (
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func matrixPath(t testing.TB,name string) string {
	t.Helper()
	dir:=os.Getenv("PHOTO_EXR_PERF_MATRIX")
	if dir=="" {t.Skip("performance matrix not requested")}
	return filepath.Join(dir,name+".exr")
}
func matrixLayers(n int) []string {
	l:=[]string{"RGB"}
	for i:=1;i<n-1;i++ {
		// Fixture labels have two digits.
		l=append(l,"aov"+string(rune('0'+i/10))+string(rune('0'+i%10)))
	}
	return append(l,"depth.Z")
}
func TestDecoderMatrixParity(t *testing.T) {
	for _,codec:=range []string{"NONE","RLE","ZIPS","ZIP"} {
		p:=matrixPath(t,codec+"_2048x1080_3")
		for _,layer:=range matrixLayers(3) {
			for _,limit:=range []int{384,0} {
				a,e:=readEXR(p,limit,0,0,layer)
				if e!=nil {t.Fatal(codec,layer,e)}
				b,e:=readEXRCore(p,limit,0,0,layer)
				if e!=nil {t.Fatal(codec,layer,e)}
				if a.W!=b.W||a.H!=b.H||a.Layer!=b.Layer||a.DataWindow!=b.DataWindow||a.DisplayWindow!=b.DisplayWindow||a.ViewWindow!=b.ViewWindow||a.HasAlpha!=b.HasAlpha||a.Space!=b.Space||!reflect.DeepEqual(a.Layers,b.Layers)||len(a.Data)!=len(b.Data){t.Fatal("metadata mismatch",codec,layer)}
				for i,v:=range a.Data {if math.Float32bits(v)!=math.Float32bits(b.Data[i]){t.Fatalf("%s %s component %d: %g != %g",codec,layer,i,v,b.Data[i])}}
			}
		}
	}
}

func BenchmarkEXRDecoderMatrix(b *testing.B) {
	cases:=[]struct{name string; native bool}{
		{"NONE_2048x1080_3",true},{"RLE_2048x1080_3",true},{"ZIPS_2048x1080_3",true},{"ZIP_2048x1080_3",true},
		{"PIZ_2048x1080_3",false},{"DWAA_2048x1080_3",false},{"DWAB_2048x1080_3",false},{"PXR24_2048x1080_3",false},{"B44_2048x1080_3",false},{"B44A_2048x1080_3",false},
		{"ZIP_4096x2160_12",true},{"ZIP_2048x1080_30",true},{"ZIP_1281x721_36",true},{"ZIP_5120x2880_3",true},
	}
	for _,c:=range cases {
		p:=matrixPath(b,c.name)
		for _,size:=range []struct{name string;limit int}{{"thumb",384},{"preview",1920},{"original",0}} {
			for _,d:=range []struct{name string;read func(string,int,int,int,string,...bool)(*linearImage,error)}{{"go",readEXR},{"core",readEXRCore}} {
				if d.name=="go"&&!c.native {continue}
				b.Run(c.name+"/"+size.name+"/"+d.name,func(b *testing.B){
					run:=func(){if _,e:=d.read(p,size.limit,0,0,"RGB");e!=nil{b.Fatal(e)}}
					run();b.ReportAllocs();b.ResetTimer()
					for i:=0;i<b.N;i++ {run()}
				})
			}
		}
	}
}

// This harness deliberately uses only APIs present in v0.40.0 so both
// executables can be measured on the same Windows runner, with the same DLL.
func BenchmarkEXROpenStableCompatible(b *testing.B) {
	for _,name:=range []string{"ZIP_2048x1080_3","ZIP_4096x2160_12","ZIP_2048x1080_30","ZIP_1281x721_36","ZIP_5120x2880_3","PIZ_2048x1080_3","DWAA_2048x1080_3"} {
		p:=matrixPath(b,name)
		for _,size:=range []struct{name string;full bool}{{"preview",false},{"original",true}} {
			b.Run(name+"/"+size.name,func(b *testing.B){
				q:=request{path:p,full:size.full,look:defaultLook};q.look.View="ACES Rec.709"
				run:=func(){if decodeColor(q,1920,0,0)==nil{b.Fatal("decodeColor failed")}}
				run();b.ReportAllocs();b.ResetTimer()
				for i:=0;i<b.N;i++ {run()}
			})
		}
	}
}

func BenchmarkSDROpenStableCompatible(b *testing.B) {
	im:=image.NewNRGBA(image.Rect(0,0,4096,2160))
	for i:=0;i<len(im.Pix);i+=4 {im.Pix[i]=byte(i/4);im.Pix[i+1]=byte(i/16);im.Pix[i+2]=byte(i/128);im.Pix[i+3]=255}
	for _,ext:=range []string{".jpg",".png"} {
		p:=filepath.Join(b.TempDir(),"image"+ext)
		f,e:=os.Create(p);if e!=nil{b.Fatal(e)}
		if ext==".jpg"{e=jpeg.Encode(f,im,&jpeg.Options{Quality:92})}else{e=png.Encode(f,im)}
		f.Close();if e!=nil{b.Fatal(e)}
		b.Run(ext,func(b *testing.B){
			q:=request{path:p}
			run:=func(){if decodeSized(q,1920,0,0)==nil{b.Fatal("SDR decode failed")}}
			run();b.ReportAllocs();b.ResetTimer()
			for i:=0;i<b.N;i++ {run()}
		})
	}
}
