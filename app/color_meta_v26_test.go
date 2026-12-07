package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatColorDefaultsV26(t *testing.T) {
	for _, c := range []struct{ path, view string }{
		{"frame.EXR", "ACES Rec.709"}, {"sky.hdr", "sRGB"}, {"sky.hdri", "sRGB"}, {"sky.rgbe", "sRGB"},
	} {
		k := resolvedLookForPath(c.path, autoViewerLook())
		if k.View != c.view || k.Input != "Auto" { t.Fatal(c, k) }
		k.View = "Raw"
		if resolvedLookForPath(c.path, k).View != "Raw" { t.Fatal("manual view lost") }
	}
	if formatLookIndex("a.exr") == formatLookIndex("a.hdr") { t.Fatal("format state not separate") }
	b := append([]byte("#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 1 +X 1\n"), 128,64,32,129)
	l,e := decodeRGBE(bytes.NewReader(b),0,0,0)
	if e != nil || l.Space != "Linear sRGB (assumed)" { t.Fatal(l,e) }
}

func TestMetadataPriorityV26(t *testing.T) {
	const fallback = "ACEScg (assumed)"
	for _, c := range []struct{
		name, primaries string
		flag bool
		tags [][2]string
		want, why string
	}{
		{"filmlight", "", false, [][2]string{
			{"uk.ltd.filmlight.InputColourSpace","Sony: Linear / S-Gamut3 / Venice"},
			{"uk.ltd.filmlight.ViewingColourSpace","ACES: Linear / AP0"},
			{"uk.ltd.filmlight.WorkingColourSpace","ACEScct: ACEScct / AP1"},
			{"nuke/input/colorspace","ACES2065-1"},
		}, fallback,"Assumed"},
		{"ap1", "ACEScg", false, [][2]string{{"colorspace","ACES2065-1"}}, "ACEScg","conflict"},
		{"stale flag", "ACEScg", true, nil, "ACEScg","conflict"},
		{"real AP0", "ACES2065-1", true, nil, "ACES2065-1","Chromaticities"},
		{"flag only", "", true, nil, "ACES2065-1","ACES flag"},
		{"linear", "Linear sRGB", false, nil, "Linear sRGB","Chromaticities"},
		{"ID over stale chroma", "ACES2065-1", true, [][2]string{{"colorInteropID","lin_ap1_scene"}}, "ACEScg","conflict"},
		{"ID AP0", "", false, [][2]string{{"colorInteropID","lin_ap0_scene"}}, "ACES2065-1","colorInteropID"},
		{"direct tag", "", false, [][2]string{{"ocio:colorspace","ACES: Linear / AP1"}}, "ACEScg","Color space tag"},
		{"ambiguous", "", false, [][2]string{{"ocio:colorspace","ACES2065-1"},{"oiio:ColorSpace","ACEScg"}}, fallback,"Conflict"},
		{"unknown primaries", "Unknown primaries (linear sRGB assumed)", false, [][2]string{{"ocio:colorspace","ACEScg"}}, "ACEScg","unrecognized"},
		{"log not linear", "", false, [][2]string{{"ColorSpace","ACEScct: ACEScct / AP1"}}, fallback,"Assumed"},
	} {
		t.Run(c.name,func(t *testing.T){
			m:=colorMetadata{primaries:c.primaries,aces:c.flag}
			for _,kv:=range c.tags { m.add(kv[0],kv[1]) }
			s,w:=m.resolve(fallback)
			if s!=c.want || !strings.Contains(w,c.why) { t.Fatal(s,w) }
			n:=colorMetadata{primaries:c.primaries,aces:c.flag}
			for i:=len(c.tags)-1;i>=0;i-- { n.add(c.tags[i][0],c.tags[i][1]) }
			s2,w2:=n.resolve(fallback)
			if s2!=s || w2!=w { t.Fatal("attribute order changed result",s2,w2,s,w) }
		})
	}
}

// Header parsing regression using a real existing EXR header. Pixel offsets
// are not read here; the Windows integration test below reads actual pixels.
func TestEXRHeaderColorV26(t *testing.T) {
	data,e:=os.ReadFile(filepath.Join("..","tests","fixtures","exr0.exr"))
	if e!=nil { t.Fatal(e) }
	attr:=func(name,typ string,v []byte) []byte {
		b:=[]byte(name+"\x00"+typ+"\x00")
		var sz [4]byte
		le.PutUint32(sz[:],uint32(len(v)))
		b=append(b,sz[:]...)
		return append(b,v...)
	}
	var chrom [32]byte
	for i,x:=range []float32{.713,.293,.165,.830,.128,.044,.32168,.33767} { le.PutUint32(chrom[i*4:],math.Float32bits(x)) }
	f,e:=os.CreateTemp(t.TempDir(),"*.exr")
	if e!=nil { t.Fatal(e) }
	defer f.Close()
	f.Write(data[:8])
	f.Write(attr("colorInteropID","string",[]byte("lin_ap1_scene")))
	f.Write(attr("uk.ltd.filmlight.ViewingColourSpace","string",[]byte("ACES: Linear / AP0")))
	f.Write(attr("uk.ltd.filmlight.WorkingColourSpace","string",[]byte("ACEScct: ACEScct / AP1")))
	f.Write(attr("chromaticities","chromaticities",chrom[:]))
	f.Write(attr("ocio:colorspace","string",[]byte("ACES2065-1")))
	f.Write(data[8:])
	f.Seek(0,0)
	h,e:=parseEXR(f)
	if e!=nil || h.Space!="ACEScg" || !strings.Contains(h.ColorSource,"conflict") { t.Fatal(h,e) }
}
