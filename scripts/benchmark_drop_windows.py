"""Exercise real WM_DROPFILES into a running empty Photo Lite Fast window."""
import argparse
import ctypes as c
from ctypes import wintypes as w
import json
import os
from pathlib import Path
import shutil
import statistics
import struct
import subprocess
import tempfile
import time

from benchmark_startup_windows import u, main_window, wait_for, copy_portable
from benchmark_sdr_startup_windows import fixtures

k = c.WinDLL("kernel32", use_last_error=True)
k.GlobalAlloc.argtypes = [w.UINT, c.c_size_t]
k.GlobalAlloc.restype = w.HGLOBAL
k.GlobalLock.argtypes = [w.HGLOBAL]
k.GlobalLock.restype = c.c_void_p
k.GlobalUnlock.argtypes = [w.HGLOBAL]
k.GlobalFree.argtypes = [w.HGLOBAL]
k.GlobalFree.restype = w.HGLOBAL

def shell_drop(hwnd, path):
    # DROPFILES struct followed by a UTF-16 double-NUL-terminated file list.
    payload = struct.pack("<IiiII", 20, 0, 0, 0, 1) + (str(path)+"\0\0").encode("utf-16-le")
    h = k.GlobalAlloc(0x42, len(payload))
    if not h:
        raise RuntimeError("GlobalAlloc failed")
    ptr = k.GlobalLock(h)
    if not ptr:
        k.GlobalFree(h)
        raise RuntimeError("GlobalLock failed")
    c.memmove(ptr, payload, len(payload))
    k.GlobalUnlock(h)
    if not u.PostMessageW(hwnd, 0x233, h, 0):
        k.GlobalFree(h)
        raise RuntimeError("WM_DROPFILES failed")
    # Receiver owns the handle via DragFinish.

def read_trace(trace):
    try:
        return json.loads(trace.read_text(encoding="utf8"))
    except (ValueError, OSError):
        return None

def run_drop(app, image, trace):
    env = os.environ.copy()
    env["PHOTO_LITE_DROP_TRACE"] = str(trace)
    ready = trace.with_suffix(".startup.json")
    env["PHOTO_LITE_STARTUP_TRACE"] = str(ready)
    proc = subprocess.Popen([str(app)], cwd=app.parent, env=env)
    try:
        wait_for(lambda: read_trace(ready) is not None, 10)
        hwnd = main_window(proc.pid)
        if not hwnd:
            raise RuntimeError("missing viewer window")
        shell_drop(hwnd, image)
        wait_for(lambda: read_trace(trace) is not None, 30)
        events = read_trace(trace)
        times = {e["name"]: e["from_main_ms"] for e in events}
        for name in ("drop_received", "first_decode_ready", "first_image_drawn"):
            if name not in times:
                raise RuntimeError(f"missing {name}: {events}")
        if "drop_loading_drawn" in times and times["drop_loading_drawn"] < 95:
            raise RuntimeError(f"loading painted too early: {events}")
        print(image.name, times, flush=True)
        canvas = u.FindWindowExW(hwnd, None, "FotosFastCanvas", None)
        if not canvas:
            raise RuntimeError("canvas missing")
        if image.name == "panorama_4k.hdr":
            u.PostMessageW(canvas, 0x100, 0x7a, 0) # fullscreen
        if not u.PostMessageW(canvas, 0x100, 0x1b, 0):
            raise RuntimeError("could not send Escape")
        if proc.wait(timeout=5) != 0:
            raise RuntimeError("Escape did not close cleanly")
        print("Escape close: pass", flush=True)
        return times
    finally:
        hwnd = main_window(proc.pid)
        if hwnd:
            u.PostMessageW(hwnd, 0x10, 0, 0)
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait(timeout=5)

def main():
    p = argparse.ArgumentParser()
    p.add_argument("--candidate", type=Path, required=True)
    args = p.parse_args()
    rows = []
    with tempfile.TemporaryDirectory(prefix="plf-drop-") as tmp:
        temp = Path(tmp)
        exe = args.candidate.resolve()
        app = copy_portable(exe, temp/"candidate", exe.parent)
        images = fixtures(temp)
        # Small valid legacy RGBE panorama, exercises the native HDR path.
        hdr = temp/"sample.hdr"
        hdr.write_bytes(b"#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 4 +X 4\n"+bytes([128,64,32,129])*16)
        images["hdr"] = hdr
        # A 4K equirectangular HDRI in Radiance scanline RLE encoding.
        panorama = temp/"panorama_4k.hdr"
        width, height = 4096, 2048
        scan = bytearray([2, 2, width >> 8, width & 255])
        for value in (128, 64, 32, 129):
            left = width
            while left:
                count = min(127, left)
                scan.extend((128 + count, value))
                left -= count
        panorama.write_bytes(b"#?RADIANCE\nFORMAT=32-bit_rle_rgbe\n\n-Y 2048 +X 4096\n"+bytes(scan)*height)
        images["hdr_4k"] = panorama
        exr = Path(__file__).resolve().parents[1]/"tests/extended-fixtures/multi_ZIP.exr"
        if not exr.is_file():
            raise RuntimeError(f"EXR fixture missing: {exr}")
        images["exr"] = exr
        for label, image in images.items():
            for i in range(3):
                times = run_drop(app, image, temp/f"{label}-{i}.json")
                rows.append({"case":label,"trial":i,**times})
                Path("drop-results.json").write_text(json.dumps(rows, indent=2), encoding="utf8")
    Path("drop-results.json").write_text(json.dumps(rows, indent=2), encoding="utf8")
    print("| Case | Drop to image (ms) | Loading observed |", flush=True)
    print("|---|---:|---:|", flush=True)
    for label in images:
        group = [r for r in rows if r["case"]==label]
        print(f"| {label} | {statistics.median(r['first_image_drawn']-r['drop_received'] for r in group):.1f} | {sum('drop_loading_drawn' in r for r in group)}/{len(group)} |",flush=True)

if __name__ == "__main__":
    main()
