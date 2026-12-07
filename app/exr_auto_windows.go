//go:build windows

package main

import "os"

type exrBatchDecoder func(string,int,int,int,[]string,<-chan struct{},...bool)([]*linearImage,error)

func readEXRAuto(path string,limit,mw,mh int,layer string,overscan ...bool)(*linearImage,error) {
	out,err:=readEXRAutoBatch(path,limit,mw,mh,[]string{layer},nil,overscan...)
	if err!=nil{return nil,err}
	return out[0],nil
}
func readEXRAutoBatch(path string,limit,mw,mh int,layers []string,done <-chan struct{},overscan ...bool)([]*linearImage,error) {
	return readEXRAutoWith(path,limit,mw,mh,layers,done,func(p string,l,w,h int,a []string,d <-chan struct{},o ...bool)([]*linearImage,error){
		return readEXRCoreBatchMode(p,l,w,h,a,0,true,d,o...)
	},overscan...)
}
func readEXRAutoWith(path string,limit,mw,mh int,layers []string,done <-chan struct{},coreDecode exrBatchDecoder,overscan ...bool)([]*linearImage,error) {
	if exrBatchCancelled(done){return nil,errEXRBatchCancelled}
	f,err:=os.Open(path)
	if err!=nil{return coreDecode(path,limit,mw,mh,layers,done,overscan...)}
	defer f.Close()
	h,err:=parseEXR(f)
	if err!=nil {
		if exrBatchCancelled(done){return nil,errEXRBatchCancelled}
		return coreDecode(path,limit,mw,mh,layers,done,overscan...)
	}
	if h.Compression>3 {
		return coreDecode(path,limit,mw,mh,layers,done,overscan...)
	}
	if preferEXRCore(h,limit,mw,mh,len(layers)) {
		out,coreErr:=coreDecode(path,limit,mw,mh,layers,done,overscan...)
		if coreErr==nil{return out,nil}
		if exrBatchCancelled(done){return nil,errEXRBatchCancelled}
		// Missing DLL or a Core failure: continue with the original native
		// decoder using the same parsed header. Never run both on success.
		return readEXRBatchFrom(f,h,limit,mw,mh,layers,done,overscan...)
	}
	out,err:=readEXRBatchFrom(f,h,limit,mw,mh,layers,done,overscan...)
	if err==nil||exrBatchCancelled(done){return out,err}
	return coreDecode(path,limit,mw,mh,layers,done,overscan...)
}
