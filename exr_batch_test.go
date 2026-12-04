package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Independent uncompressed multi-AOV fixture with offset windows, RGBA
// and scalar depth; values are deterministic and differ by channel.
func batchFixture(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	put := func(v int) { _ = binary.Write(&b, binary.LittleEndian, int32(v)) }
	attr := func(n, typ string, v []byte) {
		b.WriteString(n); b.WriteByte(0); b.WriteString(typ); b.WriteByte(0)
		put(len(v)); b.Write(v)
	}
	box := func(x,y,w,h int) []byte {
		v := make([]byte, 16)
		for i,n := range []int{x,y,x+w-1,y+h-1} { binary.LittleEndian.PutUint32(v[i*4:],uint32(int32(n))) }
		return v
	}
	names := []string{"A","B","G","R","depth.Z","diffuse.B","diffuse.G","diffuse.R"}
	var channels bytes.Buffer
	for _,n := range names {
		channels.WriteString(n); channels.WriteByte(0)
		_ = binary.Write(&channels,binary.LittleEndian,uint32(2))
		_ = binary.Write(&channels,binary.LittleEndian,uint32(0))
		_ = binary.Write(&channels,binary.LittleEndian,uint32(1))
		_ = binary.Write(&channels,binary.LittleEndian,uint32(1))
	}
	channels.WriteByte(0)
	put(20000630); put(2)
	attr("channels","chlist",channels.Bytes())
	attr("compression","compression",[]byte{0})
	attr("dataWindow","box2i",box(-2,-1,9,7))
	attr("displayWindow","box2i",box(0,0,6,5))
	b.WriteByte(0)
	const w,h=9,7
	rowBytes:=w*len(names)*4
	offset:=b.Len()+h*8
	for y:=0;y<h;y++ { _=binary.Write(&b,binary.LittleEndian,uint64(offset+y*(8+rowBytes))) }
	for y:=0;y<h;y++ {
		put(y-1); put(rowBytes)
		for c:=range names { for x:=0;x<w;x++ { _=binary.Write(&b,binary.LittleEndian,math.Float32bits(float32(c*100+y*10+x)/16)) } }
	}
	p:=filepath.Join(t.TempDir(),"batch.exr")
	if err:=os.WriteFile(p,b.Bytes(),0600);err!=nil {t.Fatal(err)}
	return p
}

func TestEXRBatch(t *testing.T) {
	p:=batchFixture(t)
	layers:=[]string{"RGB","diffuse","depth.Z"}
	for _,over:=range []bool{false,true} {
		for _,limit:=range []int{0,4,2} {
			out,err:=readEXRBatch(p,limit,0,0,layers,nil,over)
			if err!=nil {t.Fatal(err)}
			if len(out)!=len(layers) {t.Fatal(len(out))}
			for i,name:=range layers {
				want,e:=readEXR(p,limit,0,0,name,over)
				if e!=nil || !reflect.DeepEqual(out[i],want) {t.Fatalf("batch mismatch %s %d %v: %v",name,limit,over,e)}
				if out[i].Layer!=name {t.Fatal(out[i].Layer)}
			}
			if limit==0 && !over {
				if out[0].Data[0]!=312.0/16 || out[0].Data[3]!=12.0/16 || out[1].Data[0]!=712.0/16 || out[1].Data[3]!=1 || out[2].Data[0]!=412.0/16 || out[2].Data[1]!=out[2].Data[0] {t.Fatal("incorrect channel mapping")}
			}
		}
	}
	done:=make(chan struct{}); close(done)
	if _,e:=readEXRBatch(p,4,0,0,layers,done);!errors.Is(e,errEXRBatchCancelled){t.Fatal("cancelled batch",e)}
}
