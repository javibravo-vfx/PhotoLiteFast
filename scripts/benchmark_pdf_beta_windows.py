"""Short paired startup comparison against the exact main base commit."""
import argparse
import json
import statistics
import tempfile
from pathlib import Path
from PIL import Image, ImageDraw
from benchmark_startup_windows import run, copy_portable

def main():
    p = argparse.ArgumentParser()
    p.add_argument("--stable", type=Path, required=True)
    p.add_argument("--candidate", type=Path, required=True)
    args = p.parse_args()
    rows = []
    with tempfile.TemporaryDirectory(prefix="plf-pdf-benchmark-") as temp:
        root = Path(temp)
        apps = {k: copy_portable(v.resolve(), root/k, v.resolve().parent)
                for k,v in [("stable",args.stable),("candidate",args.candidate)]}
        im = Image.new("RGB",(3840,2160),"#7890a5")
        draw = ImageDraw.Draw(im)
        for i in range(0,3840,20):
            draw.line((i,0,3840-i,2159),fill=(i%256, (i//2)%256, 140),width=2)
        png,jpg=root/"image.png",root/"image.jpg"
        im.save(png); im.save(jpg,quality=92)
        for label,path in [("empty",None),("PNG",png),("JPG",jpg)]:
            for trial in range(3):
                for v in (("stable","candidate") if trial%2==0 else ("candidate","stable")):
                    rows.append(run(apps[v],path,root/f"{label}-{trial}-{v}.json",v,trial,label))
    Path("pdf-startup-results.json").write_text(json.dumps(rows,indent=2),encoding="utf-8")
    lines=["Fresh Windows processes, uncontrolled OS caches; median of 3 paired launches.",
           "| Case | Build | Window painted (ms) | First image (ms) | Peak working set (MiB) |",
           "|---|---|---:|---:|---:|"]
    for label in ("empty","PNG","JPG"):
        for variant in ("stable","candidate"):
            group=[r for r in rows if r["variant"]==variant and r["scenario"]==label]
            events=[{e["name"]:e["from_process_ms"] for e in r["events"]} for r in group]
            w=statistics.median(e["initial_window_painted"] for e in events)
            f="—" if label=="empty" else f'{statistics.median(e["first_image_drawn"] for e in events):.1f}'
            ram=statistics.median(r["peak_working_set_bytes"] for r in group)/1048576
            lines.append(f"| {label} | {variant} | {w:.1f} | {f} | {ram:.1f} |")
    report="\n".join(lines)+"\n"
    Path("pdf-startup-results.md").write_text(report,encoding="utf-8")
    print(report)

if __name__=="__main__":
    main()
