//go:build windows

package main

import (
    "os"
    "path/filepath"
    "strings"
    "time"
    "sync/atomic"
)

// Early foreground decoding for command-line opening and empty-viewer drops.
// Existing keyboard navigation, PNG/JPEG quality and HDR decoding stay intact.
type initialSDRLoad struct {
    path string
    done chan struct{}
    window chan uintptr
    notify atomic.Uintptr
}

// Display-referred formats decoded exactly like ordinary navigation (WIC, or
// the own TGA/PSD readers). HDR/EXR, DPX/Cineon and camera RAW keep their
// own paths and are intentionally excluded.
func initialSDRExt(path string) bool {
    switch strings.ToLower(filepath.Ext(path)) {
    case ".png",".jpg",".jpeg",".jpe",".jfif",
        ".tif",".tiff",".webp",".bmp",".dib",".gif",".ico",
        ".heic",".heif",".avif",".jxr",".wdp",
        ".tga",".psd",".psb",".dds":
        return true
    }
    return false
}

func beginInitialSDR(arg string,limit int) *initialSDRLoad {
    if !initialSDRExt(arg) && !initialSDRExt(strings.Trim(arg,"\"")) {return nil}
    path,e:=filepath.Abs(strings.Trim(arg,"\""))
    if e!=nil||!initialSDRExt(path){return nil}
    // Same request key and decoder as ordinary navigation. Register before
    // starting the worker so schedule() never opens this file twice.
    q:=req(path,false)
    if jobs[q]||cache[q]!=nil||len(jobs)>=2||pendingDeletes[docKey(path)] {return nil}
    jobs[q]=true
    initial:=&initialSDRLoad{path:path,done:make(chan struct{}),window:make(chan uintptr,1)}
    startupMark("initial_decode_dispatched_early")
    go func(){
        var p *pixels
        if isHEIFPhoto(path) {
            p=sdrPixels(q,decodeWICPreview(q,limit,0,0,func(tiny *pixels){sendHEIFPreview(q,sdrPixels(q,tiny),initial.notify.Load())}))
        } else {p=decode(q,limit)}
        directory:=false
        if p==nil {
            // Normally decodeWIC already obtains metadata after decoding.
            // Only examine the path here when decoding fails, to support
            // a folder whose name happens to end in .png/.jpg.
            if info,e:=os.Stat(path);e==nil&&info.IsDir(){directory=true}
        }
        results<-result{req:q,p:p,startupDirectory:directory}
        close(initial.done)
        // Never read HWND concurrently with native window initialization.
        h:=<-initial.window
        if h!=0 {call(user,"PostMessageW",h,doneMsg,0,0)}
    }()
    return initial
}

// Let an already-running local decode finish before showing the first frame.
// The wait is strictly bounded: a slow NAS must still show a responsive window.
func (s *initialSDRLoad) waitBriefly() {
    if s==nil{return}
    timer:=time.NewTimer(40*time.Millisecond)
    defer timer.Stop()
    select {
    case <-s.done:
    case <-timer.C:
    }
}

// The empty viewer already has a visible window: do not wait on the UI
// thread. Give quick SDR drops a short grace period before showing Loading.
const dropLoadingTimer = 0x5344
const dropLoadingGrace = 100*time.Millisecond
var dropGracePath string
var dropGraceUntil time.Time

func dropLoadingDeferred(path string) bool {
    return dropGracePath!="" && strings.EqualFold(path,dropGracePath) && time.Now().Before(dropGraceUntil)
}

func armDropLoadingGrace(path string) {
    dropGracePath=path
    grace:=dropLoadingGrace
    if isHEIFPhoto(path){grace=220*time.Millisecond}
    dropGraceUntil=time.Now().Add(grace)
    call(user,"SetTimer",hwnd,dropLoadingTimer,uintptr(grace/time.Millisecond),0)
}

func openEmptySDRDrop(path string) bool {
    // Leave established image navigation and non-SDR formats unchanged.
    if current!="" || reviewMode || contactActive() || panoramaActive() {return false}
    initial:=beginInitialSDR(path,previewLimit)
    if initial==nil {return false}
    armDropLoadingGrace(initial.path)
    initial.notify.Store(hwnd)
    initial.window<-hwnd
    openResolvedPath(initial.path,nil,nil)
    if isHEIFPhoto(initial.path){handleResults()}
    // The decoder runs in parallel with first-use GPU initialization.
    // If Direct2D is unavailable the ordinary CPU renderer still works.
    ensureTarget()
    startupMark("drop_open_dispatched")
    return true
}
