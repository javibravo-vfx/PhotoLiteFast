//go:build windows

package main

import (
    "bytes"
    "encoding/json"
    "image"
    "image/png"
    "os"
    "path/filepath"
    "runtime"
    "sort"
    "syscall"
    "testing"
    "time"
    "unsafe"
)

// Baseline WIC route with an explicit native-source bitmap cache before Fant.
func decodeWICCachedTrial(q request, limit, maxW, maxH int) *pixels {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr := call(ole, "CoInitializeEx", 0, 0)
	if failed(hr) {
		return nil
	}
	defer call(ole, "CoUninitialize")
	cls := guid{0xcacaf262, 0x9370, 0x4615, [8]byte{0xa1, 0x3b, 0x9f, 0x55, 0x39, 0xda, 0x4c, 0x0a}}
	iid := guid{0xec5ec8a9, 0xc395, 0x4314, [8]byte{0x9c, 0x77, 0x54, 0xd7, 0xa9, 0x35, 0xff, 0x70}}
	var f, dec, src, meta, rot, scaler, conv uintptr
	if failed(call(ole, "CoCreateInstance", uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&f)))) || f == 0 {
		return nil
	}
	defer com(f, 2)
	path, e := syscall.UTF16PtrFromString(q.path)
	if e != nil {
		return nil
	}
	if failed(com(f, 3, uintptr(unsafe.Pointer(path)), 0, 0x80000000, 0, uintptr(unsafe.Pointer(&dec)))) || dec == 0 {
		return nil
	}
	defer com(dec, 2)
	if failed(com(dec, 13, 0, uintptr(unsafe.Pointer(&src)))) || src == 0 {
		return nil
	}
	defer com(src, 2)
	source := src
	// EXIF orientation from JPEG/TIFF and other common WIC metadata paths.
	if !failed(com(src, 8, uintptr(unsafe.Pointer(&meta)))) && meta != 0 {
		orientation := 0
		for _, name := range []string{"/app1/ifd/{ushort=274}", "/ifd/{ushort=274}", "/eXIf/ifd/{ushort=274}"} {
			key, _ := syscall.UTF16PtrFromString(name)
			var val [24]byte
			if !failed(com(meta, 5, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&val[0])))) {
				vt := *(*uint16)(unsafe.Pointer(&val[0]))
				if vt == 18 || vt == 2 || vt == 19 || vt == 3 {
					orientation = int(*(*uint16)(unsafe.Pointer(&val[8])))
				}
				call(ole, "PropVariantClear", uintptr(unsafe.Pointer(&val[0])))
				if orientation > 0 {
					break
				}
			}
		}
		com(meta, 2)
		modes := map[int]uintptr{2: 8, 3: 2, 4: 16, 5: 9, 6: 1, 7: 17, 8: 3}
		if mode, ok := modes[orientation]; ok && !failed(com(f, 13, uintptr(unsafe.Pointer(&rot)))) && rot != 0 {
			defer com(rot, 2)
			if !failed(com(rot, 8, source, mode)) {
				source = rot
			}
		}
	}
	var ow, oh uint32
	if failed(com(source, 3, uintptr(unsafe.Pointer(&ow)), uintptr(unsafe.Pointer(&oh)))) || ow == 0 || oh == 0 {
		return nil
	}
	w, h := int(ow), int(oh)
	if maxW > 0 && maxH > 0 {
		w, h = fitExport(w, h, maxW, maxH)
	} else if !q.full && max(w, h) > limit {
		r := float64(limit) / float64(max(w, h))
		w, h = max(1, int(float64(w)*r+.5)), max(1, int(float64(h)*r+.5))
	}
	if w != int(ow) || h != int(oh) {
		var bitmap uintptr
		if failed(com(f, 18, source, 2, uintptr(unsafe.Pointer(&bitmap)))) || bitmap == 0 { return nil }
		defer com(bitmap, 2)
		source = bitmap
		if failed(com(f, 11, uintptr(unsafe.Pointer(&scaler)))) || scaler == 0 {
			return nil
		}
		defer com(scaler, 2)
		if failed(com(scaler, 8, source, uintptr(w), uintptr(h), 3)) {
			return nil
		}
		source = scaler
	}
	if int64(w)*int64(h) > maxFullPixels {
		return nil
	}
	if failed(com(f, 10, uintptr(unsafe.Pointer(&conv)))) || conv == 0 {
		return nil
	}
	defer com(conv, 2)
	format := guid{0x6fddc324, 0x4e03, 0x4bfe, [8]byte{0xb1, 0x85, 0x3d, 0x77, 0x76, 0x8d, 0xc9, 0x10}}
	if failed(com(conv, 8, source, uintptr(unsafe.Pointer(&format)), 0, 0, 0, 0)) {
		return nil
	}
	data := make([]byte, w*h*4)
	if failed(com(conv, 7, 0, uintptr(w*4), uintptr(len(data)), uintptr(unsafe.Pointer(&data[0])))) {
		return nil
	}
	runtime.KeepAlive(data)
	var fileSize int64 = -1
	st, err := os.Lstat(q.path)
	if err == nil {
		fileSize = st.Size()
	}
	return &pixels{w: w, h: h, origW: int(ow), origH: int(oh), data: data, fileSize: fileSize, info: st}
}


func pngScaleMemoryTrial(p *pixels,limit int) *pixels {
    runtime.LockOSThread()
    defer runtime.UnlockOSThread()
    if failed(call(ole,"CoInitializeEx",0,0)){return nil}
    defer call(ole,"CoUninitialize")
    cls:= guid{0xcacaf262, 0x9370, 0x4615, [8]byte{0xa1, 0x3b, 0x9f, 0x55, 0x39, 0xda, 0x4c, 0x0a}}
    iid:=guid{0xec5ec8a9,0xc395,0x4314,[8]byte{0x9c,0x77,0x54,0xd7,0xa9,0x35,0xff,0x70}}
    var f,bitmap,scaler uintptr
    if failed(call(ole,"CoCreateInstance",uintptr(unsafe.Pointer(&cls)),0,1,uintptr(unsafe.Pointer(&iid)),uintptr(unsafe.Pointer(&f))))||f==0{return nil}
    defer com(f,2)
    format:=guid{0x6fddc324,0x4e03,0x4bfe,[8]byte{0xb1,0x85,0x3d,0x77,0x76,0x8d,0xc9,0x10}}
    // Factory CreateBitmapFromMemory (20), preserving the original BGRA bytes.
    if failed(com(f,20,uintptr(p.w),uintptr(p.h),uintptr(unsafe.Pointer(&format)),uintptr(p.w*4),uintptr(len(p.data)),uintptr(unsafe.Pointer(&p.data[0])),uintptr(unsafe.Pointer(&bitmap))))||bitmap==0{return nil}
    defer com(bitmap,2)
    defer runtime.KeepAlive(p)
    w,h:=p.w,p.h
    if max(w,h)>limit {
        r:=float64(limit)/float64(max(w,h))
        w,h=max(1,int(float64(w)*r+.5)),max(1,int(float64(h)*r+.5))
    }
    if failed(com(f,11,uintptr(unsafe.Pointer(&scaler))))||scaler==0{return nil}
    defer com(scaler,2)
    if failed(com(scaler,8,bitmap,uintptr(w),uintptr(h),3)){return nil}
    data:=make([]byte,w*h*4)
    if failed(com(scaler,7,0,uintptr(w*4),uintptr(len(data)),uintptr(unsafe.Pointer(&data[0])))){return nil}
    runtime.KeepAlive(data)
    return &pixels{w:w,h:h,origW:p.origW,origH:p.origH,data:data,fileSize:p.fileSize,info:p.info}
}

func pngGoFullTrial(path string) *pixels {
    f,e:= os.Open(path);if e!=nil{return nil};defer f.Close()
    im,e:=png.Decode(f);if e!=nil{return nil}
    b:=im.Bounds()
    w,h:=b.Dx(),b.Dy()
    out:=make([]byte,w*h*4)
    var src []byte;var stride int
    switch v:=im.(type){
    case *image.NRGBA: src,stride=v.Pix,v.Stride
    case *image.RGBA: src,stride=v.Pix,v.Stride // RGB PNG is opaque
    default: return nil
    }
    for y:=0;y<h;y++{for x:=0;x<w;x++{i:=y*stride+x*4;j:=(y*w+x)*4;out[j],out[j+1],out[j+2],out[j+3]=src[i+2],src[i+1],src[i],src[i+3]}}
    return &pixels{w:w,h:h,origW:w,origH:h,data:out}
}
func pngEqual(a,b *pixels) bool {
    return a!=nil&&b!=nil&&a.w==b.w&&a.h==b.h&&bytes.Equal(a.data,b.data)
}
type pngResult struct {
    Case string `json:"case"`
    Mode string `json:"mode"`
    Limit int `json:"limit"`
    MS float64 `json:"ms"`
    Equal bool `json:"equal"`
    Bytes int64 `json:"file_bytes"`
    OutBytes int `json:"output_bytes"`
}
func TestLargePNGComparison(t *testing.T){
    dir:=os.Getenv("PHOTO_PNG_FIXTURES");if dir==""{t.Skip("fixture path missing")}
    files,e:=filepath.Glob(filepath.Join(dir,"*.png"));if e!=nil||len(files)==0{t.Fatal("missing fixtures")}
    var results []pngResult
    for _,path:=range files{
        q:=request{path:path}
        full:=q;full.full=true
        f:=decodeWIC(full,0,0,0);if f==nil{t.Fatal(path,"full decode")}
        for _,limit:=range []int{2560,4096}{
            ref:=decodeWIC(q,limit,0,0);if ref==nil{t.Fatal(path,"preview decode")}
            modes:=[]struct{name string;run func()*pixels;expected *pixels}{
                {"WIC preview",func()*pixels{return decodeWIC(q,limit,0,0)},ref},
                {"WIC source cache",func()*pixels{return decodeWICCachedTrial(q,limit,0,0)},ref},
                {"WIC full + memory Fant",func()*pixels{p:=decodeWIC(full,0,0,0);if p==nil{return nil};return pngScaleMemoryTrial(p,limit)},ref},
                {"Memory Fant only",func()*pixels{return pngScaleMemoryTrial(f,limit)},ref},
            }
            for _,mode:=range modes{
                var ms []float64;eq:=true;size:=0
                for i:=0;i<4;i++{
                    runtime.GC()
                    start:=time.Now()
                    v:=mode.run()
                    elapsed:=float64(time.Since(start))/float64(time.Millisecond)
                    if v==nil{eq=false;break}
                    ms=append(ms,elapsed);eq=eq&&pngEqual(v,mode.expected);size=len(v.data)
                }
                sort.Float64s(ms)
                med:=-1.0;if len(ms)>0{med=(ms[(len(ms)-1)/2]+ms[len(ms)/2])/2}
                row:=pngResult{filepath.Base(path),mode.name,limit,med,eq,f.fileSize,size}
                b,_:=json.Marshal(row);t.Log(string(b));results=append(results,row)
            }
        }
        for _,mode:=range []struct{name string;run func()*pixels}{
            {"WIC full",func()*pixels{return decodeWIC(full,0,0,0)}},
            {"Go full",func()*pixels{return pngGoFullTrial(path)}},
        }{
            var ms []float64;eq:=true;size:=0
            for i:=0;i<4;i++{
                runtime.GC()
                start:=time.Now();v:=mode.run();elapsed:=float64(time.Since(start))/float64(time.Millisecond)
                if v==nil{eq=false;break}
                ms=append(ms,elapsed);eq=eq&&pngEqual(v,f);size=len(v.data)
            }
            sort.Float64s(ms);med:=-1.0;if len(ms)>0{med=(ms[(len(ms)-1)/2]+ms[len(ms)/2])/2}
            row:=pngResult{filepath.Base(path),mode.name,0,med,eq,f.fileSize,size}
            b,_:=json.Marshal(row);t.Log(string(b));results=append(results,row)
        }
    }
    out,e:=json.MarshalIndent(results,"","  ");if e!=nil{t.Fatal(e)}
    if e=os.WriteFile("png-results.json",out,0600);e!=nil{t.Fatal(e)}
}
