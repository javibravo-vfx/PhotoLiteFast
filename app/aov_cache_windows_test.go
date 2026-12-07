//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEXRAOVCache(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"revision.exr")
	if e:=os.WriteFile(path,[]byte{1},0600);e!=nil {t.Fatal(e)}
	info,e:=os.Stat(path);if e!=nil {t.Fatal(e)}
	base:=request{path:path,look:defaultLook}
	rgb:=base;rgb.look.Layer="RGB"
	diffuse:=base;diffuse.look.Layer="diffuse"
	full:=rgb;full.full=true
	over:=rgb;over.overscan=true
	pano:=rgb;pano.panorama=true
	l:=&linearImage{Layer:"RGB",Layers:[]string{"RGB","diffuse"},Data:make([]float32,16)}
	p:=&pixels{linear:l,data:make([]byte,16),info:info}
	v:=&pixels{linear:l,data:make([]byte,16),info:info}
	if !sameAOVSource(base,rgb,p)||sameAOVSource(base,diffuse,p)||sameAOVSource(base,full,p)||sameAOVSource(base,over,p)||sameAOVSource(base,pano,p){t.Fatal("AOV or window identity")}
	if got:=cacheMemory(map[request]*pixels{base:p,rgb:v});got!=96 {t.Fatal("double counted linear data",got)}
	if got:=cacheMemory(map[request]*pixels{base:p,rgb:p});got!=80 {t.Fatal("double counted display data",got)}
	oldCache,oldTouched,oldBad,oldJobs,oldDiscarded,oldTextures,oldGPU:=cache,touched,bad,jobs,discardedJobs,textures,gpuBytes
	defer func(){cache,touched,bad,jobs,discardedJobs,textures,gpuBytes=oldCache,oldTouched,oldBad,oldJobs,oldDiscarded,oldTextures,oldGPU}()
	cache=map[request]*pixels{base:p,rgb:v}
	touched=map[request]uint64{base:1,rgb:2}
	bad=map[request]bool{diffuse:true}
	jobs=map[request]bool{full:true}
	discardedJobs=map[request]bool{}
	textures=map[request]uintptr{}
	gpuBytes=map[request]int64{}
	if _,got:=cachedLinear(rgb);got!=v {t.Fatal("not most recent source")}
	if invalidateEXRRevision(path,info) {t.Fatal("invalidated unchanged file")}
	if e:=os.WriteFile(path,[]byte{1,2},0600);e!=nil {t.Fatal(e)}
	info,e=os.Stat(path);if e!=nil {t.Fatal(e)}
	if !invalidateEXRRevision(path,info)||len(cache)!=0||len(bad)!=0||!discardedJobs[full] {t.Fatal("revision not invalidated")}
}
