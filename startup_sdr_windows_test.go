//go:build windows

package main

import (
    "testing"
    "time"
)

func TestInitialSDRExt(t *testing.T){
    for _,p:=range []string{"a.PNG","a.jpg","a.Jpe","a.JPEG","a.jfif","a.tif","a.TIFF","a.webp","a.bmp","a.dib","a.gif","a.ico","a.heic","a.heif","a.avif","a.jxr","a.wdp","a.tga","a.psd","a.psb","a.dds"} {
        if !initialSDRExt(p){t.Fatal(p)}
    }
    for _,p:=range []string{"a.exr","a.hdr","a.hdri","a.rgbe","a.pic","a.raw","a.dng","a.cr2","a.cr3","a.nef","a.arw","a.dpx","a.cin","a","a.jpg.tmp"} {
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
