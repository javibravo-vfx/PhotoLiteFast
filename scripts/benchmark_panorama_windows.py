"""Test-only instrumentation of two identical Windows GUI flows; no app source changes committed."""
import argparse
import json
import os
from pathlib import Path
import statistics
import subprocess
import tempfile
import time

import numpy as np
import OpenEXR
from benchmark_startup_windows import main_window, memory, copy_portable, u, wait_for

def instrument(root):
    main = root / "main.go"
    s = main.read_text(encoding="utf-8")
    a = "func wndProc(h, m, w, l uintptr) uintptr {\n\tswitch m {"
    b = a + '\n\tcase 0x80ef:\n\t\tif panoBenchPath != "" {panoBenchStart();openPanorama();return 0}'
    assert s.count(a) == 1
    # Cannot fall through Go switch; return default for the private message.
    b += '\n\t\treturn call(user,"DefWindowProcW",h,m,w,l)'
    main.write_text(s.replace(a,b), encoding="utf-8")
    p = root / "panorama_windows.go"
    s = p.read_text(encoding="utf-8")
    a = '\tcall(gdi,"SwapBuffers",p.dc)'
    assert s.count(a) == 1
    p.write_text(s.replace(a,'\tif call(gdi,"SwapBuffers",p.dc)!=0 {panoBenchFrame(p)}'), encoding="utf-8")
    (root / "panorama_bench_trace_windows.go").write_text("""//go:build windows

package main

import (
    "encoding/json"
    "os"
    "time"
)

var panoBenchPath=os.Getenv("PHOTO_LITE_PANO_BENCH")
var panoBenchT time.Time
var panoBenchFirst, panoBenchFinished bool
type panoBenchEvent struct {
    MS float64 `json:"ms"`
    Width int `json:"texture_width"`
    Height int `json:"texture_height"`
    SourceWidth int `json:"source_width"`
    Limit int `json:"gl_limit"`
    Final bool `json:"final"`
}
var panoBenchEvents []panoBenchEvent
func panoBenchStart() {
    panoBenchT=time.Now()
}
func panoBenchFrame(p *panoramaWindow) {
    if panoBenchPath==""||panoBenchT.IsZero()||panoBenchFinished||p.uploaded==nil||p.texture==0{return}
    final:=p.uploaded==cache[req(current,false)]
    if panoBenchFirst&&!final{return}
    panoBenchFirst=true
    panoBenchEvents=append(panoBenchEvents,panoBenchEvent{float64(time.Since(panoBenchT))/float64(time.Millisecond),p.texW,p.texH,p.uploaded.w,p.textureLimit,final})
    if final {
        panoBenchFinished=true
        if data,e:=json.Marshal(panoBenchEvents);e==nil{_ = os.WriteFile(panoBenchPath,data,0600)}
    }
}
""", encoding="utf-8")

def fixtures(root):
    sizes = [(4096,2048),(8192,4096)]
    cases = {}
    for width,height in sizes:
        folder=root/f"hdr-{width}"
        folder.mkdir()
        hdr=folder/"env.hdr"
        x=np.arange(width,dtype=np.uint32)
        # Spatially varying RGBE; literal scanline coding exercises real decoder.
        def literal(v):
            a=bytearray()
            for start in range(0,width,128):
                chunk=v[start:start+128].astype(np.uint8).tobytes()
                a.append(len(chunk))
                a.extend(chunk)
            return a
        with hdr.open("wb") as f:
            f.write(f"#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y {height} +X {width}\n".encode())
            for y in range(height):
                f.write(bytes([2,2,width>>8,width&255]))
                for j in range(3):
                    f.write(literal((x*(j+1)+y*(j+2))%192+32))
                f.write(literal(np.full(width,132,dtype=np.uint8)))
        cases[f"HDR {width}"]=hdr
    for width,height in sizes:
        x=np.arange(width,dtype=np.float32)[None,:]
        y=np.arange(height,dtype=np.float32)[:,None]
        ch={c:(((x*(j+1)+y*(j+2))%509)/128).astype(np.float16) for j,c in enumerate("RGB")}
        for codec in ("ZIP","PIZ"):
            folder=root/f"exr-{codec}-{width}"
            folder.mkdir()
            path=folder/"env.exr"
            with OpenEXR.File({"compression":getattr(OpenEXR,codec+"_COMPRESSION"),"type":OpenEXR.scanlineimage},ch) as f:
                f.write(str(path))
            cases[f"EXR {codec} {width}"]=path
        del ch
    return cases

def read_json(path):
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError,ValueError):
        return None

def run(exe, image, tmp, variant, case, trial):
    (exe.parent/"PhotoLiteFast.window.json").unlink(missing_ok=True)
    start=tmp/"start.json"
    pano=tmp/"pano.json"
    start.unlink(missing_ok=True)
    pano.unlink(missing_ok=True)
    env={**os.environ,"PHOTO_LITE_STARTUP_TRACE":str(start),"PHOTO_LITE_PANO_BENCH":str(pano)}
    proc=subprocess.Popen([str(exe),str(image)],cwd=exe.parent,env=env)
    try:
        wait_for(lambda: read_json(start) is not None, timeout=60)
        events={e["name"]:e["from_process_ms"] for e in read_json(start)}
        hwnd=main_window(proc.pid)
        assert hwnd and "first_image_drawn" in events, events
        u.PostMessageW(hwnd,0x80ef,0,0)
        wait_for(lambda: read_json(pano) is not None, timeout=60)
        frames=read_json(pano)
        assert frames[-1]["final"] and frames[-1]["source_width"]==4096,frames
        result={"case":case,"version":variant,"trial":trial,"open_ms":events["first_image_drawn"],
                "initial_360_ms":frames[0]["ms"],"final_360_ms":frames[-1]["ms"],
                "gap_ms":frames[-1]["ms"]-frames[0]["ms"],"frames":frames,**memory(proc)}
        print(json.dumps(result),flush=True)
        return result
    finally:
        hwnd=main_window(proc.pid)
        if hwnd:u.PostMessageW(hwnd,0x10,0,0)
        try:proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait(timeout=5)

def main():
    p=argparse.ArgumentParser()
    p.add_argument("--instrument",type=Path)
    p.add_argument("--stable",type=Path)
    p.add_argument("--candidate",type=Path)
    p.add_argument("--dll-dir",type=Path)
    args=p.parse_args()
    if args.instrument:
        instrument(args.instrument)
        return
    rows=[]
    report=Path("panorama-results.json")
    with tempfile.TemporaryDirectory(prefix="plf-pano-") as t:
        tmp=Path(t)
        apps={v:copy_portable(exe.resolve(),tmp/v,args.dll_dir.resolve()) for v,exe in (("stable",args.stable),("candidate",args.candidate))}
        cases=fixtures(tmp)
        for case,image in cases.items():
            for trial in range(3):
                for variant in (("stable","candidate") if trial%2==0 else ("candidate","stable")):
                    try:
                        rows.append(run(apps[variant],image,tmp,variant,case,trial))
                    except Exception as e:
                        print(f"FAIL {case} {variant} {trial}: {e}",flush=True)
                        rows.append({"case":case,"version":variant,"trial":trial,"error":str(e)})
                    report.write_text(json.dumps(rows,indent=2),encoding="utf-8")
    lines=["Fresh processes, warm/uncontrolled OS file cache, Windows runner OpenGL; timings to submitted SwapBuffers, not monitor scanout.",
           "| HDRI | Version | Open (ms) | 360 first (ms) | 360 final (ms) | Low-to-high gap (ms) | Texture first/final | n |",
           "|---|---|---:|---:|---:|---:|---|---:|"]
    for case in cases:
        for variant in apps:
            group=[r for r in rows if r["case"]==case and r["version"]==variant and "error" not in r]
            if not group:
                lines.append(f"| {case} | {variant} | — | — | — | — | — | 0 |")
                continue
            vals=" | ".join(f'{statistics.median(r[k] for r in group):.1f}' for k in ("open_ms","initial_360_ms","final_360_ms","gap_ms"))
            dims=", ".join(sorted({f'{r["frames"][0]["texture_width"]}/{r["frames"][-1]["texture_width"]}' for r in group}))
            lines.append(f"| {case} | {variant} | {vals} | {dims} | {len(group)} |")
    Path("panorama-results.md").write_text("\n".join(lines)+"\n",encoding="utf-8")
    print("\n".join(lines),flush=True)
    if any("error" in r for r in rows):raise SystemExit(1)

if __name__=="__main__":main()
