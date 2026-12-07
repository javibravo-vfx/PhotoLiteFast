package main

import "testing"

func TestEXRDecoderPolicy(t *testing.T){
	for _,x:=range []struct{compression,w,h,channels int;want bool}{
		{0,32,32,3,false},{3,2048,1080,3,false},{3,2048,1080,8,true},
		{0,2048,1080,8,true},{1,2048,1080,8,true},{2,2048,1080,8,true},
		{3,4096,2160,34,true},{3,1281,721,100,true},{3,640,480,100,false},
		{4,64,64,3,true},{9,64,64,3,true},{-1,2048,1080,8,false},
	}{
		h:=exrHeader{Compression:x.compression,W:x.w,H:x.h,Channels:make([]exrChannel,x.channels)}
		for _,limit:=range []int{0,384,1920}{
			if got:=preferEXRCore(h,limit,0,0,1);got!=x.want{t.Fatal(x,limit,got)}
		}
	}
}
