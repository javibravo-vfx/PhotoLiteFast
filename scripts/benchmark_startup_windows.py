"""Fresh-process startup comparison. OS disk cache is NOT flushed.

Both executables must contain the same opt-in startup trace instrumentation.
All launches use isolated temporary portable directories, never user settings.
"""
import argparse
import ctypes as c
from ctypes import wintypes as w
import json
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import tempfile
import time

import numpy as np
from PIL import Image

u = c.WinDLL("user32", use_last_error=True)
ps = c.WinDLL("psapi", use_last_error=True)
ENUM = c.WINFUNCTYPE(w.BOOL, w.HWND, w.LPARAM)
u.EnumWindows.argtypes = [ENUM, w.LPARAM]
u.GetWindowThreadProcessId.argtypes = [w.HWND, c.POINTER(w.DWORD)]
u.GetClassNameW.argtypes = [w.HWND, w.LPWSTR, c.c_int]
u.FindWindowExW.argtypes = [w.HWND, w.HWND, w.LPCWSTR, w.LPCWSTR]
u.FindWindowExW.restype = w.HWND
u.IsWindowVisible.argtypes = [w.HWND]
u.PostMessageW.argtypes = [w.HWND, w.UINT, w.WPARAM, w.LPARAM]

class Mem(c.Structure):
    _fields_ = [("cb", w.DWORD), ("PageFaultCount", w.DWORD)] + [
        (n, c.c_size_t) for n in (
            "PeakWorkingSetSize", "WorkingSetSize", "QuotaPeakPagedPoolUsage",
            "QuotaPagedPoolUsage", "QuotaPeakNonPagedPoolUsage",
            "QuotaNonPagedPoolUsage", "PagefileUsage", "PeakPagefileUsage",
            "PrivateUsage")]

ps.GetProcessMemoryInfo.argtypes = [w.HANDLE, c.POINTER(Mem), w.DWORD]
ps.GetProcessMemoryInfo.restype = w.BOOL

def memory(proc):
    m = Mem()
    m.cb = c.sizeof(m)
    if not ps.GetProcessMemoryInfo(w.HANDLE(int(proc._handle)), c.byref(m), m.cb):
        raise RuntimeError("GetProcessMemoryInfo failed")
    return {"working_set_bytes": m.WorkingSetSize,
            "peak_working_set_bytes": m.PeakWorkingSetSize,
            "private_bytes": m.PrivateUsage}

def main_window(pid):
    found = []
    @ENUM
    def each(hwnd, unused):
        value = w.DWORD()
        u.GetWindowThreadProcessId(hwnd, c.byref(value))
        if value.value == pid:
            name = c.create_unicode_buffer(128)
            u.GetClassNameW(hwnd, name, len(name))
            if name.value == "FotosFastMain":
                found.append(hwnd)
        return True
    u.EnumWindows(each, 0)
    return found[0] if found else None

def panels(hwnd, visible=False):
    n, child = 0, None
    while True:
        child = u.FindWindowExW(hwnd, child, "FotosReviewPanel", None)
        if not child:
            return n
        if not visible or u.IsWindowVisible(child):
            n += 1

def wait_for(pred, timeout=5):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        if pred():
            return
        time.sleep(.01)
    raise RuntimeError("GUI state did not reach expected condition")

def copy_portable(exe, dest, dll_dir):
    dest.mkdir()
    shutil.copy2(exe, dest / "PhotoLiteFast.exe")
    for p in dll_dir.glob("*.dll"):
        shutil.copy2(p, dest / p.name)
    return dest / "PhotoLiteFast.exe"

def run(exe, image, trace, variant, trial, label):
    # These settings belong only to the benchmark's temporary copy.
    for name in ("PhotoLiteFast.window.json",):
        (exe.parent / name).unlink(missing_ok=True)
    env = os.environ.copy()
    env["PHOTO_LITE_STARTUP_TRACE"] = str(trace)
    args = [str(exe)]
    if image:
        args.append(str(image))
    proc = subprocess.Popen(args, cwd=exe.parent, env=env)
    try:
        deadline = time.monotonic() + 30
        events = None
        while time.monotonic() < deadline:
            if proc.poll() is not None:
                raise RuntimeError(f"{variant} {label} exited: {proc.returncode}")
            if trace.exists():
                try:
                    events = json.loads(trace.read_text(encoding="utf-8"))
                    break
                except (ValueError, OSError):
                    pass
            time.sleep(.01)
        if events is None:
            raise RuntimeError(f"{variant} {label} startup trace timed out")
        by_name = {event["name"]: event["from_process_ms"] for event in events}
        required = ["main", "initial_window_painted"]
        if image:
            required += ["first_decode_ready", "first_image_drawn"]
        if any(name not in by_name or by_name[name] < 0 for name in required):
            raise RuntimeError(f"incomplete process trace: {variant} {label} {events}")
        hwnd = main_window(proc.pid)
        if not hwnd:
            raise RuntimeError("main window missing")
        record = {"variant": variant, "scenario": label, "trial": trial,
                  "events": events, **memory(proc), "initial_panel_count": panels(hwnd)}
        if variant == "candidate":
            expected = 1 if image else 0
            if record["initial_panel_count"] != expected:
                raise RuntimeError(f"unexpected eager panel count {record}")
            if label == "jpg" and trial == 0:
                # M activates Review Mode. Verify lazy child creation and the
                # ability to return to the normal viewer, without writing notes.
                u.PostMessageW(hwnd, 0x100, 0x4d, 0)
                wait_for(lambda: panels(hwnd) == 5 and panels(hwnd, True) >= 4)
                u.PostMessageW(hwnd, 0x100, 0x4d, 0)
                wait_for(lambda: panels(hwnd, True) == 1)
                record["review_lazy_smoke"] = "pass"
        print(variant, label, trial, {k: round(by_name[k], 2) for k in required}, flush=True)
        return record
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
    p.add_argument("--stable", type=Path, required=True)
    p.add_argument("--candidate", type=Path, required=True)
    p.add_argument("--report", type=Path, default=Path("startup-results.json"))
    p.add_argument("--trials", type=int, default=4)
    args = p.parse_args()
    report = args.report.resolve()
    candidate, stable = args.candidate.resolve(), args.stable.resolve()
    root = Path(__file__).resolve().parents[1]
    rows = []
    with tempfile.TemporaryDirectory(prefix="plf-startup-") as tmp:
        temp = Path(tmp)
        apps = {"stable": copy_portable(stable, temp / "stable", candidate.parent),
                "candidate": copy_portable(candidate, temp / "candidate", candidate.parent)}
        fixtures = {}
        x = np.arange(3840, dtype=np.uint16)[None, :]
        y = np.arange(2160, dtype=np.uint16)[:, None]
        rgb = np.stack(((x+y)%256, (2*x+y)%256, (x+3*y)%256), axis=-1).astype(np.uint8)
        image = Image.fromarray(rgb)
        for ext in ("jpg", "png"):
            folder = temp / ext
            folder.mkdir()
            target = folder / ("image." + ext)
            image.save(target, quality=92) if ext == "jpg" else image.save(target)
            fixtures[ext] = target
        del image, rgb, x, y
        for label, source in [
            ("exr_zip", root / "tests/extended-fixtures/multi_ZIP.exr"),
            ("exr_piz", root / "tests/extended-fixtures/multi_PIZ.exr"),
            ("exr_4k_12aov", root / "tests/perf-matrix/ZIP_4096x2160_12.exr")]:
            folder = temp / label
            folder.mkdir()
            target = folder / "image.exr"
            shutil.copy2(source, target)
            fixtures[label] = target
        scenarios = {"empty": None, **fixtures}
        for label, image in scenarios.items():
            for trial in range(args.trials):
                order = ("stable", "candidate") if trial % 2 == 0 else ("candidate", "stable")
                for variant in order:
                    trace = temp / f"{label}-{trial}-{variant}.json"
                    rows.append(run(apps[variant], image, trace, variant, trial, label))
                    report.write_text(json.dumps({"cache_note": "Fresh process; OS file cache uncontrolled; not cold-disk proof", "runs": rows}, indent=2), encoding="utf-8")
    lines = ["Fresh process; OS file cache uncontrolled. First observation is not a cold-disk measurement.",
             "Times are from Windows process creation to app paint; not compositor/monitor scanout.",
             "", "| Case | Version | First window (ms) | Median subsequent window (ms) | First image (ms) | Median subsequent image (ms) | Median peak WS to frame (MiB) |",
             "|---|---|---:|---:|---:|---:|---:|"]
    for label in scenarios:
        for variant in ("stable", "candidate"):
            subset = [r for r in rows if r["scenario"] == label and r["variant"] == variant]
            values = [{e["name"]:e["from_process_ms"] for e in r["events"]} for r in subset]
            def fmt(key, first):
                v = [a[key] for a in (values[:1] if first else values[1:] or values) if key in a]
                return f"{statistics.median(v):.1f}" if v else "—"
            lines.append(f"| {label} | {variant} | {fmt('initial_window_painted', True)} | {fmt('initial_window_painted', False)} | {fmt('first_image_drawn', True)} | {fmt('first_image_drawn', False)} | {statistics.median(r['peak_working_set_bytes'] for r in subset)/1048576:.1f} |")
    summary = "\n".join(lines) + "\n"
    report.with_suffix(".md").write_text(summary, encoding="utf-8")
    print(summary, flush=True)

if __name__ == "__main__":
    main()
