//go:build windows

package main

import (
    "math"
    "os"
    "path/filepath"
    "testing"
    "strings"
)

func TestPortableExtendedDecoder(t *testing.T) {
    dir := os.Getenv("PHOTO_EXR_EXTENDED_FIXTURES")
    if dir == "" { t.Skip("Extended decoder fixtures not requested") }
    for _, codec := range []string{"PIZ", "DWAA", "DWAB", "PXR24", "B44", "B44A"} {
        t.Run(codec, func(t *testing.T) {
            p := filepath.Join(dir, codec+".exr")
            if _, err := readEXR(p, 0, 0, 0, ""); err == nil {
                t.Fatal("fixture unexpectedly supported without Extended")
            }
            for _, limit := range []int{0, 32} {
                img, err := readEXRCore(p, limit, 0, 0, "")
                if err != nil { t.Fatal(err) }
                w,h := 96,64
                if limit != 0 { w,h = 32,21 }
                if img.W != w || img.H != h { t.Fatalf("size %dx%d != %dx%d",img.W,img.H,w,h) }
                for _, xy := range [][2]int{{0,0},{w/2,h/2},{w-1,h-1}} {
                    i := 4*(xy[1]*w+xy[0])
                    for ch, want := range []float64{.5,.25,.125,1} {
                        got := float64(img.Data[i+ch])
                        if math.IsNaN(got) || math.Abs(got-want) > .05 { t.Fatalf("pixel %v channel %d: %v != %v", xy,ch,got,want) }
                    }
                }
            }
        })
    }

    t.Run("metadata parity", func(t *testing.T) {
        a,err:=readEXR(filepath.Join(dir,"metadata_ZIP.exr"),0,0,0,"")
        if err!=nil { t.Fatal(err) }
        b,err:=readEXRCore(filepath.Join(dir,"metadata_PIZ.exr"),0,0,0,"")
        if err!=nil { t.Fatal(err) }
        if a.Space!="ACEScg" || b.Space!=a.Space || b.ColorSource!=a.ColorSource || !strings.Contains(a.ColorSource,"conflict") {
            t.Fatal(a.Space,a.ColorSource,b.Space,b.ColorSource)
        }
    })
}
