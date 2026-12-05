//go:build windows

package main

import (
    "encoding/binary"
    "encoding/json"
    "os"
    "path/filepath"
    "runtime"
    "sort"
    "syscall"
    "testing"
    "time"
    "unsafe"
)

// Experimental only: decode 8-bit RGB(A), preserve WIC resizing and
// premultiplied BGRA conversion; compare byte-for-byte against WIC.
func pngScaleStraightTrial(p *pixels,limit int) *pixels {
    runtime.LockOSThread()
    defer runtime.UnlockOSThread()
    if failed(call(ole,"CoInitializeEx",0,0)){return nil}
    defer call(ole,"CoUninitialize")
    cls:= guid{0xcacaf262, 0x9370, 0x4615, [8]byte{0xa1, 0x3b, 0x9f, 0x55, 0x39, 0xda, 0x4c, 0x0a}}
    iid:=guid{0xec5ec8a9,0xc395,0x4314,[8]byte{0x9c,0x77,0x54,0xd7,0xa9,0x35,0xff,0x70}}
    var f,bitmap,scaler,conv uintptr
    if failed(call(ole,"CoCreateInstance",uintptr(unsafe.Pointer(&cls)),0,1,uintptr(unsafe.Pointer(&iid)),uintptr(unsafe.Pointer(&f))))||f==0{return nil}
    defer com(f,2)
    format:=guid{0x6fddc324,0x4e03,0x4bfe,[8]byte{0xb1,0x85,0x3d,0x77,0x76,0x8d,0xc9,0x0f}}
    // Factory CreateBitmapFromMemory (20), preserving the original BGRA bytes.
    if failed(com(f,20,uintptr(p.w),uintptr(p.h),uintptr(unsafe.Pointer(&format)),uintptr(p.w*4),uintptr(len(p.data)),uintptr(unsafe.Pointer(&p.data[0])),uintptr(unsafe.Pointer(&bitmap))))||bitmap==0{return nil}
    defer com(bitmap,2)
    defer runtime.KeepAlive(p)
    w,h:=p.w,p.h
    if max(w,h)>limit {
        r:=float64(limit)/float64(max(w,h))
        w,h=max(1,int(float64(w)*r+.5)),max(1,int(float64(h)*r+.5))
    }
    source:=bitmap
    if w!=p.w||h!=p.h {
        if failed(com(f,11,uintptr(unsafe.Pointer(&scaler))))||scaler==0{return nil}
        defer com(scaler,2)
        if failed(com(scaler,8,bitmap,uintptr(w),uintptr(h),3)){return nil}
        source=scaler
    }
    format=guid{0x6fddc324,0x4e03,0x4bfe,[8]byte{0xb1,0x85,0x3d,0x77,0x76,0x8d,0xc9,0x10}}
    if failed(com(f,10,uintptr(unsafe.Pointer(&conv))))||conv==0{return nil}
    defer com(conv,2)
    if failed(com(conv,8,source,uintptr(unsafe.Pointer(&format)),0,0,0,0)){return nil}
    data:=make([]byte,w*h*4)
    if failed(com(conv,7,0,uintptr(w*4),uintptr(len(data)),uintptr(unsafe.Pointer(&data[0])))){return nil}
    runtime.KeepAlive(data)
    return &pixels{w:w,h:h,origW:p.origW,origH:p.origH,data:data,fileSize:p.fileSize,info:p.info}
}



func spngTrial(path string,dll *syscall.LazyDLL,limit int) *pixels {
    file,e:=os.ReadFile(path);if e!=nil||len(file)<33{return nil}
    w,h:=int(binary.BigEndian.Uint32(file[16:20])),int(binary.BigEndian.Uint32(file[20:24]))
    if file[24]!=8||(file[25]!=2&&file[25]!=6)||w<=0||h<=0||int64(w)*int64(h)>maxFullPixels{return nil}
    ctx,_,_:=dll.NewProc("spng_ctx_new").Call(0)
    if ctx==0{return nil}
    defer runtime.KeepAlive(file)
    defer dll.NewProc("spng_ctx_free").Call(ctx)
    ret,_,_:=dll.NewProc("spng_set_png_buffer").Call(ctx,uintptr(unsafe.Pointer(&file[0])),uintptr(len(file)))
    if ret!=0{return nil}
    var size uintptr
    ret,_,_=dll.NewProc("spng_decoded_image_size").Call(ctx,1,uintptr(unsafe.Pointer(&size)))
    if ret!=0||size!=uintptr(w*h*4){return nil}
    raw:=make([]byte,int(size))
    ret,_,_=dll.NewProc("spng_decode_image").Call(ctx,uintptr(unsafe.Pointer(&raw[0])),size,1,1)
    runtime.KeepAlive(raw)
    if ret!=0{return nil}
    for i:=0;i<len(raw);i+=4{raw[i],raw[i+2]=raw[i+2],raw[i]}
    info,_:=os.Stat(path)
    p:=&pixels{w:w,h:h,origW:w,origH:h,data:raw,fileSize:int64(len(file)),info:info}
    return pngScaleStraightTrial(p,limit)
}
func TestNativePNGComparison(t *testing.T){
    dir:=os.Getenv("PHOTO_PNG_FIXTURES");path:=os.Getenv("PHOTO_SPNG_DLL")
    if dir==""||path==""{t.Skip("native benchmark not requested")}
    dll:=syscall.NewLazyDLL(path)
    if e:=dll.Load();e!=nil{t.Fatal(e)}
    files,_:=filepath.Glob(filepath.Join(dir,"*.png"))
    if len(files)==0{t.Fatal("no fixtures")}
    var rows []pngResult
    for _,file:=range files{
        if filepath.Base(file)=="4096x2160_gray16.png"{continue}
        q:=request{path:file}
        for _,limit:=range []int{2560,4096,8192}{
            ref:=decodeWIC(q,limit,0,0);if ref==nil{t.Fatal("baseline decode",file)}
            for _,mode:=range []struct{name string;run func()*pixels}{
                {"WIC",func()*pixels{return decodeWIC(q,limit,0,0)}},
                {"libspng + WIC Fant/convert",func()*pixels{return spngTrial(file,dll,limit)}},
            }{
                var ms []float64;eq:=true;size:=0
                for i:=0;i<4;i++{
                    runtime.GC();start:=time.Now();v:=mode.run()
                    duration:=float64(time.Since(start))/float64(time.Millisecond)
                    if v==nil{eq=false;break}
                    ms=append(ms,duration);eq=eq&&pngEqual(v,ref);size=len(v.data)
                }
                sort.Float64s(ms);med:=-1.0;if len(ms)>0{med=(ms[(len(ms)-1)/2]+ms[len(ms)/2])/2}
                row:=pngResult{filepath.Base(file),mode.name,limit,med,eq,ref.fileSize,size}
                rows=append(rows,row);b,_:=json.Marshal(row);t.Log(string(b))
            }
        }
    }
    b,e:=json.MarshalIndent(rows,"","  ");if e!=nil{t.Fatal(e)}
    if e=os.WriteFile("png-native-results.json",b,0600);e!=nil{t.Fatal(e)}
}
