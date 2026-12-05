//go:build windows

package main

import (
	"encoding/json"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// Opt-in diagnostics only. No files, clocks or process queries are performed
// on the regular startup path beyond checking the environment variable.
type startupEvent struct {
	Name string `json:"name"`
	FromMainMS float64 `json:"from_main_ms"`
	FromProcessMS float64 `json:"from_process_ms"`
}
var startupTracePath string
var startupTraceStart time.Time
var startupProcessOffset float64
var startupEvents []startupEvent
var startupTraceFlushed bool

func startStartupTrace() {
	startupTracePath=os.Getenv("PHOTO_LITE_STARTUP_TRACE")
	if startupTracePath=="" {return}
	startupTraceStart=time.Now()
	var created,exited,kernelTime,userTime syscall.Filetime
	ok:=call(kernel,"GetProcessTimes",^uintptr(0),uintptr(unsafe.Pointer(&created)),uintptr(unsafe.Pointer(&exited)),uintptr(unsafe.Pointer(&kernelTime)),uintptr(unsafe.Pointer(&userTime)))
	if ok!=0 {
		born:=time.Unix(0,created.Nanoseconds())
		startupProcessOffset=float64(startupTraceStart.Sub(born))/float64(time.Millisecond)
		if startupProcessOffset<0 {startupProcessOffset=0}
	} else {startupProcessOffset=-1}
}
func startupHas(name string) bool {
	if startupTracePath=="" {return false}
	for _,e:=range startupEvents {if e.Name==name{return true}}
	return false
}
func startupMark(name string) {
	if startupTracePath==""||startupTraceFlushed||startupHas(name) {return}
	ms:=float64(time.Since(startupTraceStart))/float64(time.Millisecond)
	process:=-1.0
	if startupProcessOffset>=0 {process=startupProcessOffset+ms}
	startupEvents=append(startupEvents,startupEvent{name,ms,process})
}
func startupFlush() {
	if startupTracePath==""||startupTraceFlushed {return}
	startupTraceFlushed=true
	data,err:=json.MarshalIndent(startupEvents,"","  ")
	if err==nil {_=os.WriteFile(startupTracePath,data,0600)}
}

 // Separate opt-in timing for a shell drop into an already-open viewer.
var dropTraceActive bool
func beginDropTrace() {
    path:=os.Getenv("PHOTO_LITE_DROP_TRACE")
    if path=="" {return}
    startupTracePath=path
    startupTraceStart=time.Now()
    startupProcessOffset=0
    startupEvents=nil
    startupTraceFlushed=false
    dropTraceActive=true
    startupMark("drop_received")
}
