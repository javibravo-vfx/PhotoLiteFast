package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func windowFixture(t *testing.T, data, display exrWindow) string {
	t.Helper()
	var b bytes.Buffer
	put32 := func(v int) { binary.Write(&b,binary.LittleEndian,int32(v)) }
	attr := func(name,typ string,v []byte) {
		b.WriteString(name); b.WriteByte(0); b.WriteString(typ); b.WriteByte(0)
		put32(len(v)); b.Write(v)
	}
	box := func(w exrWindow) []byte {
		v:=make([]byte,16)
		for i,n:=range []int{w.X,w.Y,w.X+w.W-1,w.Y+w.H-1} { binary.LittleEndian.PutUint32(v[i*4:],uint32(int32(n))) }
		return v
	}
	put32(20000630);put32(2)
	ch:=make([]byte,19); ch[0]='R'
	binary.LittleEndian.PutUint32(ch[2:],2)
	binary.LittleEndian.PutUint32(ch[10:],1)
	binary.LittleEndian.PutUint32(ch[14:],1)
	attr("channels","chlist",ch)
	attr("compression","compression",[]byte{0})
	attr("dataWindow","box2i",box(data))
	attr("displayWindow","box2i",box(display))
	b.WriteByte(0)
	offset:=b.Len()+data.H*8
	for y:=0;y<data.H;y++ { binary.Write(&b,binary.LittleEndian,uint64(offset+y*(8+data.W*4))) }
	for y:=0;y<data.H;y++ {
		put32(data.Y+y);put32(data.W*4)
		for x:=0;x<data.W;x++ { binary.Write(&b,binary.LittleEndian,math.Float32bits(float32(1+y*data.W+x))) }
	}
	p:=filepath.Join(t.TempDir(),"windows.exr")
	if err:=os.WriteFile(p,b.Bytes(),0600);err!=nil { t.Fatal(err) }
	return p
}

func TestEXRDisplayAndDataWindows(t *testing.T) {
	d:=exrWindow{1,1,2,2}; f:=exrWindow{0,0,4,4}
	l,err:=readEXR(windowFixture(t,d,f),0,0,0,"")
	if err!=nil { t.Fatal(err) }
	if l.OW!=4 || l.OH!=4 || l.DataWindow!=d || l.DisplayWindow!=f { t.Fatal("wrong windows",l) }
	if l.Data[0]!=0 || l.Data[3]!=0 || l.Data[(1*4+1)*4]!=1 || l.Data[(2*4+2)*4]!=4 || l.Data[(2*4+2)*4+3]!=1 { t.Fatal("incorrect offset or undefined pixel alpha",l.Data) }
}
func TestEXROverscanNegativeOffset(t *testing.T) {
	d:=exrWindow{-1,-1,4,4}; f:=exrWindow{0,0,2,2}
	p:=windowFixture(t,d,f)
	l,err:=readEXR(p,0,0,0,"")
	if err!=nil { t.Fatal(err) }
	if l.OW!=2 || l.OH!=2 || l.Data[0]!=6 || l.Data[12]!=11 { t.Fatal("display crop",l) }
	l,err=readEXR(p,0,0,0,"",true)
	if err!=nil { t.Fatal(err) }
	if l.OW!=4 || l.OH!=4 || l.ViewWindow!=d || l.Data[0]!=1 || l.Data[60]!=16 { t.Fatal("overscan",l) }
	l,err=readEXR(p,2,0,0,"",true)
	if err!=nil { t.Fatal(err) }
	if l.W!=2 || l.H!=2 || l.Data[0]!=1 || l.Data[12]!=11 { t.Fatal("preview sampling",l) }
}
