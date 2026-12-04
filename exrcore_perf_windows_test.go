//go:build windows

package main

import (
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCoreParallelParity(t *testing.T) {
	dir:=os.Getenv("PHOTO_EXR_EXTENDED_FIXTURES")
	if dir=="" {t.Skip("extended fixtures not requested")}
	for _,name:=range []string{"multi_PIZ","multi_DWAA","multi_DWAB","multi_ZIP","multi_tiled"} {
		t.Run(name,func(t *testing.T){
			for _,layer:=range []string{"RGB","diffuse","depth.Z"} {
				for _,limit:=range []int{0,384,32} {
					p:=filepath.Join(dir,name+".exr")
					ref,e:=readEXRCoreMode(p,limit,0,0,layer,1,false)
					if e!=nil{t.Fatal(layer,limit,e)}
					for _,mode:=range []struct{workers int;reuse bool}{{1,true},{4,true},{0,true}} {
						got,e:=readEXRCoreMode(p,limit,0,0,layer,mode.workers,mode.reuse)
						if e!=nil{t.Fatal(layer,limit,mode,e)}
						if got.W!=ref.W||got.H!=ref.H||got.Layer!=ref.Layer||got.ViewWindow!=ref.ViewWindow||got.DisplayWindow!=ref.DisplayWindow||got.DataWindow!=ref.DataWindow||got.Space!=ref.Space||got.ColorSource!=ref.ColorSource||got.HasAlpha!=ref.HasAlpha||!reflect.DeepEqual(got.Layers,ref.Layers)||len(got.Data)!=len(ref.Data){t.Fatal("metadata or geometry mismatch",layer,limit,mode)}
						for i,v:=range ref.Data {if math.Float32bits(v)!=math.Float32bits(got.Data[i]){t.Fatalf("%s limit %d mode %+v pixel component %d: %g != %g",layer,limit,mode,i,v,got.Data[i])}}
					}
				}
			}
		})
	}
}
func BenchmarkCoreMultichannel(b *testing.B) {
	dir:=os.Getenv("PHOTO_EXR_EXTENDED_FIXTURES")
	if dir=="" {b.Skip("extended fixtures not requested")}
	for _,name:=range []string{"multi_PIZ","multi_DWAA","multi_DWAB","multi_ZIP","multi_tiled"}{
		for _,mode:=range []struct{name string;workers int;reuse bool}{{"serial",1,false},{"reuse",1,true},{"parallel",0,true}}{
			b.Run(name+"/"+mode.name,func(b *testing.B){
				p:=filepath.Join(dir,name+".exr")
				// Warm the OS cache; this measures repeated decoding, not cold storage.
				if _,e:=readEXRCoreMode(p,1280,0,0,"RGB",mode.workers,mode.reuse);e!=nil{b.Fatal(e)}
				b.ReportAllocs()
				b.ResetTimer()
				for i:=0;i<b.N;i++{if _,e:=readEXRCoreMode(p,1280,0,0,"RGB",mode.workers,mode.reuse);e!=nil{b.Fatal(e)}}
			})
		}
	}
}
