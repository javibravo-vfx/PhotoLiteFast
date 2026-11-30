package main

import (
	"os"
	"testing"
)

func BenchmarkDisplay4K(b *testing.B) {
	l := &linearImage{W: 3840, H: 2160, Space: "ACEScg", Data: make([]float32, 3840*2160*4)}
	for i := range l.Data {
		l.Data[i] = float32(i%103) / 61
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		displayLinear(l, defaultLook)
	}
}
func BenchmarkEXR(b *testing.B) {
	path := os.Getenv("BENCH_EXR")
	if path == "" {
		b.Skip()
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, e := readEXR(path, 0, 0, 0, ""); e != nil {
			b.Fatal(e)
		}
	}
}
func BenchmarkACES4K(b *testing.B) {
	l := &linearImage{W: 3840, H: 2160, Space: "ACEScg", Data: make([]float32, 3840*2160*4)}
	for i := range l.Data {
		l.Data[i] = float32(i%103) / 61
	}
	initACES()
	k := defaultLook
	k.View = "ACES sRGB"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		displayLinear(l, k)
	}
}
func BenchmarkHDR(b *testing.B) {
	path := os.Getenv("BENCH_HDR")
	if path == "" {
		b.Skip()
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, e := readHDR(path, 0, 0, 0); e != nil {
			b.Fatal(e)
		}
	}
}
