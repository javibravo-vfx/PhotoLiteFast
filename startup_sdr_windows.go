//go:build windows

package main

import (
    "os"
    "path/filepath"
    "strings"
    "time"
)

// Only the cold command-line path for common SDR still images is affected.
// Existing keyboard navigation, PNG/JPEG quality and HDR decoding stay intact.
type initialSDRLoad struct {
    path string
    done chan struct{}
    window chan uintptr
}

func initialSDRExt(path string) bool {
    switch strings.ToLower(filepath.Ext(path)) {
    case ".png",".jpg",".jpeg",".jpe",".jfif":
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
    if jobs[q]||cache[q]!=nil {return nil}
    jobs[q]=true
    initial:=&initialSDRLoad{path:path,done:make(chan struct{}),window:make(chan uintptr,1)}
    startupMark("initial_decode_dispatched_early")
    go func(){
        p:=decode(q,limit)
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
