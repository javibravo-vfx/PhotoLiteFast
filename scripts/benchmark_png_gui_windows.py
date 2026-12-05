"""Measure first GUI image from a fresh process; no production changes."""
import json
import os
from pathlib import Path
import statistics
import sys
import tempfile
from benchmark_startup_windows import copy_portable, run

def main(exe):
    rows=[]
    source=Path("tests/png-fixtures").resolve()
    report=Path("png-gui-results.json").resolve()
    with tempfile.TemporaryDirectory(prefix="plf-png-gui-") as t:
        tmp=Path(t)
        apps={v:copy_portable(exe,tmp/v,exe.parent) for v in ("stable","candidate")}
        # Make sure every image is alone in its folder (no background neighbour read).
        import shutil
        fixtures={}
        for image in sorted(source.glob("*.png")):
            folder=tmp/image.stem
            folder.mkdir()
            fixtures[image.stem]=folder/image.name
            shutil.copy2(image,fixtures[image.stem])
        for case,image in fixtures.items():
            for trial in range(4):
                for variant in (("stable","candidate") if trial%2==0 else ("candidate","stable")):
                    os.environ["PHOTO_LITE_PNG_DIRECT_TEST"]="1" if variant=="candidate" else "0"
                    trace=tmp/f"{case}-{trial}-{variant}.json"
                    rows.append(run(apps[variant],image,trace,variant,trial,case))
                    report.write_text(json.dumps(rows,indent=2),encoding="utf-8")
    lines=["Fresh process; OS cache uncontrolled. Actual app first frame, not monitor scanout.",
           "| PNG | Version | Decode ready ms | First image ms | Peak WS MiB |",
           "|---|---|---:|---:|---:|"]
    for case in fixtures:
        for v in apps:
            group=[r for r in rows if r["scenario"]==case and r["variant"]==v]
            events=[{e["name"]:e["from_process_ms"] for e in r["events"]} for r in group]
            d=statistics.median(e["first_decode_ready"] for e in events)
            f=statistics.median(e["first_image_drawn"] for e in events)
            mem=statistics.median(r["peak_working_set_bytes"] for r in group)/1048576
            lines.append(f"| {case} | {v} | {d:.1f} | {f:.1f} | {mem:.1f} |")
    txt="\n".join(lines)+"\n"
    report.with_suffix(".md").write_text(txt,encoding="utf-8")
    print(txt,flush=True)

if __name__=="__main__":
    main(Path(sys.argv[1]).resolve())
