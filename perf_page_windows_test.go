//go:build windows

package main

import "testing"

func BenchmarkEXRPageMatrix(b *testing.B) {
	for _,c:=range []struct{name string;n int}{{"ZIP_2048x1080_3",3},{"ZIP_4096x2160_12",12},{"ZIP_2048x1080_30",30},{"ZIP_1281x721_36",36}} {
		p:=matrixPath(b,c.name)
		layers:=matrixLayers(c.n)
		if len(layers)>12 {layers=layers[:12]}
		for _,mode:=range []string{"go-repeated","go-batch","core-repeated","core-batch"} {
			b.Run(c.name+"/"+mode,func(b *testing.B){
				run:=func(){
					switch mode {
					case "go-repeated":for _,l:=range layers {if _,e:=readEXR(p,384,0,0,l);e!=nil{b.Fatal(e)}}
					case "core-repeated":for _,l:=range layers {if _,e:=readEXRCore(p,384,0,0,l);e!=nil{b.Fatal(e)}}
					case "go-batch":if _,e:=readEXRBatch(p,384,0,0,layers,nil);e!=nil{b.Fatal(e)}
					case "core-batch":if _,e:=readEXRCoreBatch(p,384,layers,nil);e!=nil{b.Fatal(e)}
					}
				}
				run();b.ReportAllocs();b.ResetTimer()
				for i:=0;i<b.N;i++ {run()}
			})
		}
	}
}
