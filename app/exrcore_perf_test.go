package main

import "testing"

func TestCoreSampleRange(t *testing.T){
	for extent:=1;extent<=35;extent++ {
		for size:=1;size<=extent;size++ {
			for start:=-2;start<=extent+2;start++ {
				for length:=1;length<=9;length++ {
					want:=false
					for x:=start;x<start+length;x++ {if _,ok:=sampleEXR(x,extent,size);ok {want=true}}
					if got:=coreSampleRange(start,length,extent,size);got!=want {t.Fatalf("range %d/%d extent %d size %d: %v vs %v",start,length,extent,size,got,want)}
				}
			}
		}
	}
}
func TestCoreWorkerCount(t *testing.T) {
	for _,x:=range []struct{chunks,cpus int;pixels int64;unpacked uint64;want int}{
		{1,16,1000000,1000000,1},
		{32,16,1000,1000,1},
		{32,16,32768,1<<20,4},
		{32,2,32768,1<<20,2},
		{32,16,32768,64<<20,1},
	} {
		if got:=coreWorkerCount(x.chunks,x.cpus,x.pixels,x.unpacked);got!=x.want{t.Fatal(x,got)}
	}
}
