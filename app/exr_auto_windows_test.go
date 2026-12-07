//go:build windows

package main

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEXRAutoPolicyFallback(t *testing.T){
	calls:=0
	fake:=func(string,int,int,int,[]string,<-chan struct{},...bool)([]*linearImage,error){
		calls++;return nil,errors.New("simulated missing OpenEXRCore")
	}
	p:=batchFixture(t)
	got,e:=readEXRAutoWith(p,4,0,0,[]string{"RGB","diffuse"},nil,fake)
	if e!=nil||len(got)!=2||calls!=0{t.Fatal("small native file should not load Core",e,calls)}
	p=matrixPath(t,"ZIP_2048x1080_3")
	want,e:=readEXR(p,384,0,0,"RGB")
	if e!=nil{t.Fatal(e)}
	got,e=readEXRAutoWith(p,384,0,0,[]string{"RGB"},nil,fake)
	if e!=nil||len(got)!=1||!reflect.DeepEqual(got[0],want)||calls!=1{t.Fatal("native fallback mismatch",e,calls)}
	real,e:=readEXRAuto(p,384,0,0,"RGB")
	if e!=nil||!real.fromCore{t.Fatal("large ZIP did not select Core",e)}
	// Invalid input still follows the same failure path, never panicking.
	if _,e=readEXRAuto(filepath.Join(t.TempDir(),"missing.exr"),384,0,0,"RGB");e==nil{t.Fatal("missing EXR accepted")}
}
