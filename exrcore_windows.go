//go:build windows

package main

// Optional OpenEXRCore 3.5.2 C ABI bridge. The DLL is loaded only on EXR fallback,
// from the executable directory, never from the current working directory.
// API layout: https://github.com/AcademySoftwareFoundation/openexr/tree/v3.5.2/src/lib/OpenEXRCore
import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const coreDLL = "OpenEXRCore_v_3_5_2_OpenImageIO_v3_2.dll"

var coreOnce sync.Once
var core *syscall.DLL
var coreProcs map[string]*syscall.Proc
var coreErr error

func loadCore() error {
	coreOnce.Do(func() {
		exe, e := os.Executable()
		if e != nil {
			coreErr = e
			return
		}
		path := filepath.Join(filepath.Dir(exe), coreDLL)
		core, e = syscall.LoadDLL(path)
		if e != nil {
			coreErr = e
			return
		}
		coreProcs = map[string]*syscall.Proc{}
		for _, name := range strings.Fields("start_read finish get_count get_storage get_channels get_data_window get_display_window get_compression get_scanlines_per_chunk get_tile_sizes get_tile_counts read_scanline_chunk_info read_tile_chunk_info decoding_initialize decoding_update decoding_choose_default_routines decoding_run decoding_destroy attr_get_chromaticities attr_get_int attr_get_string") {
			p, e := core.FindProc("exr_" + name)
			if e != nil {
				coreErr = e
				return
			}
			coreProcs[name] = p
		}
	})
	return coreErr
}

//go:uintptrescapes
func coreCall(name string, args ...uintptr) error {
	p := coreProcs[name]
	if p == nil {
		return errors.New("OpenEXR procedure unavailable")
	}
	r, _, _ := p.Call(args...)
	if int32(r) != 0 {
		return fmt.Errorf("OpenEXR %s: %d", name, int32(r))
	}
	return nil
}
func cptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }
func cString(p uintptr) string {
	if p == 0 {
		return ""
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(p)), 256)
	for i, v := range b {
		if v == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

type coreChannelEntry struct {
	Length, Alloc int32
	Name          uintptr
	Kind          int32
	Linear        uint8
	_             [3]byte
	XS, YS        int32
}
type coreChannelList struct {
	Count, Alloc int32
	Entries      uintptr
}
type coreChunk struct {
	Index, X, Y, H, W                                  int32
	LX, LY, Type, Compression                          uint8
	Offset, Packed, Unpacked, SampleOffset, SampleSize uint64
}
type coreChannel struct {
	Name                    uintptr
	H, W, XS, YS            int32
	Linear                  uint8
	Bytes                   int8
	Kind                    uint16
	UserBytes               int16
	UserKind                uint16
	PixelStride, LineStride int32
	Output                  uintptr
}

// ABI 3.5.2 x64: 528-byte decode pipeline, only the public header fields are read.
type corePipeline struct {
	Size     uintptr
	Channels uintptr
	Count    int16
	Flags    uint16
	Part     int32
	Context  uintptr
	Chunk    coreChunk
	Rest     [432]byte
}

func coreChannels(ctx uintptr, part int) ([]exrChannel, error) {
	var p uintptr
	if e := coreCall("get_channels", ctx, uintptr(part), cptr(&p)); e != nil || p == 0 {
		return nil, errors.New("invalid EXR channel list")
	}
	cl := (*coreChannelList)(unsafe.Pointer(p))
	if cl.Count < 1 || cl.Count > 1024 || cl.Entries == 0 {
		return nil, errors.New("invalid EXR channel list")
	}
	entries := unsafe.Slice((*coreChannelEntry)(unsafe.Pointer(cl.Entries)), int(cl.Count))
	out := make([]exrChannel, 0, len(entries))
	for _, c := range entries {
		if c.Length < 1 || c.Length > 255 || c.Name == 0 {
			return nil, errors.New("invalid channel name")
		}
		name := string(unsafe.Slice((*byte)(unsafe.Pointer(c.Name)), int(c.Length)))
		out = append(out, exrChannel{name, int(c.Kind), int(c.XS), int(c.YS)})
	}
	return out, nil
}
func readEXRCore(path string, limit, mw, mh int, layer string, overscan ...bool) (*linearImage, error) {
	return readEXRCoreMode(path,limit,mw,mh,layer,0,true,overscan...)
}

// workers=0 selects a bounded automatic count; workers=1/reuse=false is
// the sequential reference path (with corrected pipeline cleanup).
func readEXRCoreMode(path string, limit, mw, mh int, layer string, workers int, reuse bool, overscan ...bool) (*linearImage, error) {
	if e := loadCore(); e != nil {
		return nil, e
	}
	if unsafe.Sizeof(corePipeline{}) != 528 || unsafe.Sizeof(coreChannel{}) != 48 || unsafe.Sizeof(coreChunk{}) != 64 || unsafe.Sizeof(coreChannelEntry{}) != 32 {
		return nil, errors.New("unsupported EXR ABI")
	}
	name, e := syscall.BytePtrFromString(path)
	if e != nil {
		return nil, e
	}
	var ctx uintptr
	if e = coreCall("start_read", cptr(&ctx), cptr(name), 0); e != nil {
		return nil, e
	}
	defer func() { coreCall("finish", cptr(&ctx)) }()
	var count int32
	if e = coreCall("get_count", ctx, cptr(&count)); e != nil || count < 1 || count > 256 {
		return nil, errors.New("unsupported EXR part count")
	}
	type partLayer struct {
		part        int
		storage     int32
		name, label string
		channels    []exrChannel
	}
	var choices []partLayer
	for part := 0; part < int(count); part++ {
		var st int32
		if coreCall("get_storage", ctx, uintptr(part), cptr(&st)) != nil || st > 1 {
			continue
		}
		ch, e := coreChannels(ctx, part)
		if e != nil {
			continue
		}
		for _, v := range exrLayers(ch) {
			label := v
			if count > 1 {
				label = fmt.Sprintf("Part %d / %s", part+1, v)
			}
			choices = append(choices, partLayer{part, st, v, label, ch})
		}
	}
	if len(choices) == 0 {
		return nil, errors.New("no flat EXR parts")
	}
	choice := choices[0]
	for _, c := range choices {
		if c.label == layer {
			choice = c
			break
		}
	}
	part := uintptr(choice.part)
	var box [4]int32
	if e = coreCall("get_data_window", ctx, part, cptr(&box)); e != nil {
		return nil, e
	}
	ow, oh := int(box[2])-int(box[0])+1, int(box[3])-int(box[1])+1
	data := exrWindow{int(box[0]), int(box[1]), ow, oh}
	if !data.valid() || ow > 200000 || oh > 200000 || int64(ow)*int64(oh) > 1000000000 { return nil, errors.New("invalid EXR data window") }
	var db [4]int32
	display := data
	if e = coreCall("get_display_window", ctx, part, cptr(&db)); e != nil { return nil, e }
	display = exrWindow{int(db[0]), int(db[1]), int(db[2])-int(db[0])+1, int(db[3])-int(db[1])+1}
	if !display.valid() { display = data }
	view := exrView(data, display, overscan)
	w, h, e := linearSize(view.W, view.H, limit, mw, mh)
	if e != nil {
		return nil, e
	}
	_, sel, alpha := pickEXR(choice.channels, choice.name)
	for _, c := range choice.channels {
		if _, ok := sel[c.Name]; ok && (c.XS != 1 || c.YS != 1) {
			return nil, errors.New("subsampled display channel unsupported")
		}
	}
	var metadata colorMetadata
	space := "ACEScg (assumed)"
	var chrom [8]float32
	k, _ := syscall.BytePtrFromString("chromaticities")
	if coreCall("attr_get_chromaticities", ctx, part, cptr(k), cptr(&chrom)) == nil {
		metadata.primaries = identifyPrimaries(chrom, "Unknown primaries (linear sRGB assumed)")
	}
	k, _ = syscall.BytePtrFromString("acesImageContainerFlag")
	var aces int32
	metadata.aces = coreCall("attr_get_int", ctx, part, cptr(k), cptr(&aces)) == nil && aces == 1
	for _, name := range colorKeys {
		k, _ := syscall.BytePtrFromString(name)
		var length int32
		var value uintptr
		if coreCall("attr_get_string", ctx, part, cptr(k), cptr(&length), cptr(&value)) == nil && length > 0 && length <= 4096 && value != 0 {
			metadata.add(name, string(unsafe.Slice((*byte)(unsafe.Pointer(value)), int(length))))
		}
	}
	space, source := metadata.resolve(space)
	var comp int32
	coreCall("get_compression", ctx, part, cptr(&comp))
	codec := fmt.Sprintf("EXR %d", comp)
	names := []string{"None", "RLE", "ZIPS", "ZIP", "PIZ", "PXR24", "B44", "B44A", "DWAA", "DWAB", "HTJ2K256", "HTJ2K32", "LJ2K", "ZSTD"}
	if comp >= 0 && int(comp) < len(names) {
		codec = names[comp]
	}
	l := &linearImage{W: w, H: h, OW: view.W, OH: view.H, DataWindow: data, DisplayWindow: display, ViewWindow: view, Data: make([]float32, w*h*4), Space: space, ColorSource: source, Codec: codec, Layer: choice.label, HasAlpha: alpha}
	for _, v := range choices {
		l.Layers = append(l.Layers, v.label)
	}
	// Map the preview to its source samples once. The ranges assigned to
	// different chunks never overlap, even for negative window offsets.
	type chunkTask struct {c coreChunk; ox,oy int}
	var tasks []chunkTask
	maxPixels:=int64(0)
	maxUnpacked:=uint64(0)
	add:=func(c coreChunk,ox,oy,expectedW,expectedH int)error {
		cw,ch:=int(c.W),int(c.H)
		if cw<=0||ch<=0||ox<0||oy<0||ox+cw>ow||oy+ch>oh||cw!=expectedW||ch!=expectedH||int64(cw)*int64(ch)>16000000||c.Unpacked>256<<20 {
			return errors.New("invalid EXR chunk geometry")
		}
		if reuse && (!coreSampleRange(ox+data.X-view.X,cw,view.W,w)||!coreSampleRange(oy+data.Y-view.Y,ch,view.H,h)){return nil}
		tasks=append(tasks,chunkTask{c,ox,oy})
		if pixels := int64(cw)*int64(ch); pixels > maxPixels { maxPixels = pixels }
		if c.Unpacked > maxUnpacked { maxUnpacked = c.Unpacked }
		return nil
	}
	if choice.storage==0 {
		var lines int32
		if e=coreCall("get_scanlines_per_chunk",ctx,part,cptr(&lines));e!=nil||lines<=0{return nil,errors.New("invalid scanline count")}
		for y:=0;y<oh;y+=int(lines) {
			var c coreChunk
			if e=coreCall("read_scanline_chunk_info",ctx,part,n(int(box[1])+y),cptr(&c));e!=nil{return nil,e}
			if int(c.X)!=data.X||int(c.Y)!=data.Y+y{return nil,errors.New("unexpected scanline coordinates")}
			if e=add(c,0,y,ow,min(int(lines),oh-y));e!=nil{return nil,e}
		}
	} else {
		var tw,th,nx,ny int32
		if coreCall("get_tile_sizes",ctx,part,0,0,cptr(&tw),cptr(&th))!=nil||coreCall("get_tile_counts",ctx,part,0,0,cptr(&nx),cptr(&ny))!=nil||tw<=0||th<=0||nx<=0||ny<=0||int64(nx)*int64(ny)>1000000{return nil,errors.New("invalid EXR tiles")}
		if int(nx)!=(ow-1)/int(tw)+1||int(ny)!=(oh-1)/int(th)+1{return nil,errors.New("unexpected EXR tile grid")}
		for y:=0;y<int(ny);y++ {
			for x:=0;x<int(nx);x++ {
				var c coreChunk
				if e=coreCall("read_tile_chunk_info",ctx,part,uintptr(x),uintptr(y),0,0,cptr(&c));e!=nil{return nil,e}
				ox,oy:=x*int(tw),y*int(th)
				if e=add(c,ox,oy,min(int(tw),ow-ox),min(int(th),oh-oy));e!=nil{return nil,e}
			}
		}
	}
	if len(tasks)==0{return l,nil}
	if workers<=0 {
		// Bound parallel temporary memory, including codec buffers. This is
		// an estimate rather than a hard cap on library-internal allocations.
		workers=coreWorkerCount(len(tasks),runtime.GOMAXPROCS(0),maxPixels,maxUnpacked)
	}
	workers=max(1,min(workers,min(len(tasks),4)))
	run:=func(start,end int)error {
		// Stable pinned storage throughout the lifetime of this worker's C
		// pipeline. No native pointer outlives the pinned Go allocations.
		temp:=make([]float32,int(maxPixels)*4)
		pipe:=new(corePipeline)
		pipe.Size=unsafe.Sizeof(*pipe)
		var pin runtime.Pinner
		pin.Pin(pipe);pin.Pin(&temp[0])
		defer pin.Unpin()
		initialized:=false
		destroy:=func(){
			if initialized {
				// Actual C ABI takes TWO parameters, not three.
				_ = coreCall("decoding_destroy",ctx,cptr(pipe))
				initialized=false
				*pipe=corePipeline{Size:unsafe.Sizeof(*pipe)}
			}
		}
		defer destroy()
		for _,task:=range tasks[start:end] {
			c:=task.c
			cw,ch:=int(c.W),int(c.H)
			buf:=temp[:cw*ch*4]
			clear(buf)
			for i:=3;i<len(buf);i+=4 {buf[i]=1}
			if initialized && reuse {
				if e:=coreCall("decoding_update",ctx,part,cptr(&c),cptr(pipe));e!=nil{return e}
			} else {
				destroy()
				if e:=coreCall("decoding_initialize",ctx,part,cptr(&c),cptr(pipe));e!=nil{return e}
				initialized=true
			}
			if pipe.Count<1||pipe.Count>1024||pipe.Channels==0{return errors.New("invalid decoder channels")}
			channels:=unsafe.Slice((*coreChannel)(unsafe.Pointer(pipe.Channels)),int(pipe.Count))
			gray:=false
			for i:=range channels {
				a:=&channels[i]
				j,ok:=sel[cString(a.Name)]
				if !ok {a.Output=0;continue}
				if a.W!=c.W||a.H!=c.H||a.XS!=1||a.YS!=1{return errors.New("unsupported channel sampling")}
				if j==4{j=0;gray=true}
				a.UserBytes=4;a.UserKind=2
				a.PixelStride=16;a.LineStride=int32(cw*16)
				a.Output=cptr(&buf[j])
			}
			// Re-select routines when dimensions change, including edge tiles.
			// The expensive native scratch allocations remain reusable.
			if e:=coreCall("decoding_choose_default_routines",ctx,part,cptr(pipe));e!=nil{return e}
			if e:=coreCall("decoding_run",ctx,part,cptr(pipe));e!=nil{return e}
			for y:=0;y<ch;y++ {
				dy,keepY:=sampleEXR(task.oy+y+data.Y-view.Y,view.H,h)
				if !keepY{continue}
				for x:=0;x<cw;x++ {
					dx,keepX:=sampleEXR(task.ox+x+data.X-view.X,view.W,w)
					if !keepX{continue}
					i:=(y*cw+x)*4;j:=(dy*w+dx)*4
					copy(l.Data[j:j+4],buf[i:i+4])
					if gray {l.Data[j+1],l.Data[j+2]=buf[i],buf[i]}
				}
			}
			if !reuse {destroy()}
		}
		runtime.KeepAlive(temp)
		return nil
	}
	if workers==1 {
		if e=run(0,len(tasks));e!=nil{return nil,e}
	} else {
		var wg sync.WaitGroup
		errs:=make([]error,workers)
		for i:=0;i<workers;i++ {
			wg.Add(1)
			go func(i int){defer wg.Done();errs[i]=run(i*len(tasks)/workers,(i+1)*len(tasks)/workers)}(i)
		}
		wg.Wait()
		for _,err:=range errs {if err!=nil{return nil,err}}
	}
	return l,nil
}
