package main

// True when a chunk contains at least one of the same source samples used by
// sampleEXR. All arithmetic fits int64 for the supported EXR dimensions.
func coreSampleRange(start,length,extent,size int) bool {
	lo,hi:=max(0,start),min(extent,start+length)
	if lo>=hi||size<=0||extent<=0{return false}
	if lo==0{return true}
	first:=(int64(lo-1)*int64(size))/int64(extent)+1
	if first>=int64(size){return false}
	return (first*int64(extent)+int64(size)-1)/int64(size)<int64(hi)
}

func coreWorkerCount(chunks,cpus int,pixels int64,unpacked uint64) int {
	if chunks<=1||cpus<=1{return 1}
	// Don't spin up a pool for tiny files. Estimate memory for the output
	// staging buffer and several native codec scratch buffers.
	if pixels*int64(chunks)<262144{return 1}
	per:=uint64(pixels)*16+unpacked*4
	budget:=uint64(96<<20)
	n:=min(4,min(cpus,chunks))
	if per>0 {n=min(n,int(budget/per))}
	return max(1,n)
}
