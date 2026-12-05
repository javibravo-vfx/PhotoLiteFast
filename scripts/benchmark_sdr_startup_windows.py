"""Compare actual cold command-line PNG/JPG opening against v0.41.0."""
import argparse
import json
from pathlib import Path
import statistics
import tempfile
import numpy as np
from PIL import Image
from benchmark_startup_windows import run,copy_portable

def fixtures(tmp):
    rng=np.random.default_rng(411)
    files={}
    for w,h in ((3840,2160),(7680,4320)):
        x=np.arange(w,dtype=np.uint16)[None,:]
        y=np.arange(h,dtype=np.uint16)[:,None]
        a=np.empty((h,w,3),dtype=np.uint8)
        for c in range(3):
            a[:,:,c]=((x//(c+3)+y//(c+5)+c*47)%256).astype(np.uint8)
        # Two image complexities, same source for JPEG and PNG.
        for grain in (False,True):
            if grain:
                a+=rng.integers(0,32,size=a.shape,dtype=np.uint8)
            im=Image.fromarray(a)
            for ext in ("png","jpg"):
                label=f"{ext}_{w}_{'grain' if grain else 'smooth'}"
                d=tmp/label
                d.mkdir()
                path=d/f"image.{ext}"
                if ext=="jpg":im.save(path,quality=92)
                else:im.save(path,compress_level=6)
                files[label]=path
            del im
        del a,x,y
    return files

def main():
    p=argparse.ArgumentParser()
    p.add_argument("--stable",type=Path,required=True)
    p.add_argument("--candidate",type=Path,required=True)
    args=p.parse_args()
    report=Path("sdr-startup-results.json").resolve()
    rows=[]
    with tempfile.TemporaryDirectory(prefix="plf-sdr-start-") as t:
        tmp=Path(t)
        apps={v:copy_portable(exe.resolve(),tmp/v,exe.resolve().parent) for v,exe in (("stable",args.stable),("candidate",args.candidate))}
        cases=fixtures(tmp)
        for label,image in {"empty":None,**cases}.items():
            for trial in range(4):
                for v in (("stable","candidate") if trial%2==0 else ("candidate","stable")):
                    trace=tmp/f"{label}-{trial}-{v}.json"
                    r=run(apps[v],image,trace,v,trial,label)
                    rows.append(r)
                    report.write_text(json.dumps(rows,indent=2),encoding="utf-8")
    lines=["Fresh process, uncontrolled OS cache, application paint rather than monitor scanout.",
           "| Case | Version | Window ms | First image ms | Window-to-image ms | Peak WS MiB |",
           "|---|---|---:|---:|---:|---:|"]
    for label in ("empty",*cases):
        for v in apps:
            group=[r for r in rows if r["scenario"]==label and r["variant"]==v]
            events=[{e["name"]:e["from_process_ms"] for e in r["events"]} for r in group]
            w=statistics.median(e["initial_window_painted"] for e in events)
            ram=statistics.median(r["peak_working_set_bytes"] for r in group)/1048576
            if label=="empty":line=f"| {label} | {v} | {w:.1f} | — | — | {ram:.1f} |"
            else:
                f=statistics.median(e["first_image_drawn"] for e in events)
                gap=statistics.median(max(0,e["first_image_drawn"]-e["initial_window_painted"]) for e in events)
                line=f"| {label} | {v} | {w:.1f} | {f:.1f} | {gap:.1f} | {ram:.1f} |"
            lines.append(line)
    txt="\n".join(lines)+"\n"
    report.with_suffix(".md").write_text(txt,encoding="utf-8")
    print(txt,flush=True)

if __name__=="__main__":main()
