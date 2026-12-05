//go:build windows

package main

import (
    "testing"
    "time"
)

func TestInitialSDRExt(t *testing.T){
    for _,p:=range []string{"a.PNG","a.jpg","a.Jpe","a.JPEG","a.jfif"} {
        if !initialSDRExt(p){t.Fatal(p)}
    }
    for _,p:=range []string{"a.exr","a.hdr","a.raw","a.tiff","a","a.jpg.tmp"} {
        if initialSDRExt(p){t.Fatal(p)}
    }
}

func TestInitialSDRWait(t *testing.T){
    s:=&initialSDRLoad{done:make(chan struct{})}
    before:=time.Now()
    s.waitBriefly()
    if d:=time.Since(before);d<30*time.Millisecond||d>500*time.Millisecond {t.Fatal(d)}
    close(s.done)
    before=time.Now()
    s.waitBriefly()
    if time.Since(before)>100*time.Millisecond {t.Fatal("already ready decode delayed")}
}

func TestInitialSDRDropGrace(t *testing.T) {
    oldPath,oldUntil:=dropGracePath,dropGraceUntil
    defer func(){dropGracePath,dropGraceUntil=oldPath,oldUntil}()
    dropGracePath="Image.PNG"
    dropGraceUntil=time.Now().Add(dropLoadingGrace)
    if !dropLoadingDeferred("image.png")||dropLoadingDeferred("other.png"){t.Fatal("incorrect path grace")}
    dropGraceUntil=time.Now().Add(-time.Millisecond)
    if dropLoadingDeferred("Image.PNG"){t.Fatal("expired grace")}
}
