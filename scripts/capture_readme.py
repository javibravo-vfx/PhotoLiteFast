"""Capture the actual released Photo Lite Fast GUI on an interactive Windows desktop."""
import ctypes as c
from ctypes import wintypes as wt
import json
from pathlib import Path
import subprocess
import sys
import time
from urllib.request import Request, urlopen

import numpy as np
from PIL import Image, ImageGrab

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "docs" / "screenshots"
DEMO = ROOT / "screenshot-demo"
W, H = 1440, 900


def demo():
    """Original AI-generated VFX demo frame; no external or client artwork."""
    DEMO.mkdir(exist_ok=True)
    frame = Image.open(ROOT / "docs" / "demo" / "observatory.jpg").convert("RGB")
    frame = frame.resize((W, H), Image.Resampling.LANCZOS)
    for name in ("observatory.png", "observatory_review.png"):
        frame.save(DEMO / name)

    pink = 0xff29ff
    yellow = 0x26eaff
    def mark(kind, pts, color, **kwargs):
        return dict(kind=kind, points=[dict(X=x, Y=y) for x, y in pts],
                    color=color, width=5, **kwargs)
    marks = [
        mark("arrow", [(1120, 120), (1035, 170), (870, 260)], yellow),
        mark("text", [(1000, 60)], yellow, text="Soften rim light", font_size=30),
        mark("pin", [(250, 395)], pink, number=1, font_size=36),
        mark("text", [(70, 315)], pink, text="Lift shadow detail", font_size=30),
        mark("ellipse", [(641, 425), (915, 565)], pink),
        mark("arrow", [(1000, 740), (1110, 705), (1190, 640)], yellow),
        mark("text", [(850, 765)], yellow, text="Refine fog blend", font_size=30),
    ]
    (DEMO / "observatory_review.png.review.json").write_text(
        json.dumps({"version": 1, "marks": marks}), encoding="utf-8")


u = c.windll.user32
u.FindWindowW.argtypes = [wt.LPCWSTR, wt.LPCWSTR]
u.FindWindowW.restype = wt.HWND
u.FindWindowExW.argtypes = [wt.HWND, wt.HWND, wt.LPCWSTR, wt.LPCWSTR]
u.FindWindowExW.restype = wt.HWND
u.GetWindowRect.argtypes = [wt.HWND, c.POINTER(wt.RECT)]
u.SetWindowPos.argtypes = [wt.HWND, wt.HWND, c.c_int, c.c_int, c.c_int, c.c_int, wt.UINT]
u.ShowWindow.argtypes = [wt.HWND, c.c_int]
u.SetForegroundWindow.argtypes = [wt.HWND]
u.PostMessageW.argtypes = [wt.HWND, wt.UINT, wt.WPARAM, wt.LPARAM]


u.GetClientRect.argtypes = [wt.HWND, c.POINTER(wt.RECT)]
u.ClientToScreen.argtypes = [wt.HWND, c.POINTER(wt.POINT)]
u.GetDpiForWindow.argtypes = [wt.HWND]
u.SetCursorPos.argtypes = [c.c_int, c.c_int]


def download_hdri():
    """Download a real CC0 Poly Haven environment (Grzegorz Wronkowski)."""
    target = DEMO / "mirrored_hall.hdr"
    for resolution in ("8k", "4k"):
        url = f"https://dl.polyhaven.org/file/ph-assets/HDRIs/hdr/{resolution}/mirrored_hall_{resolution}.hdr"
        try:
            with urlopen(Request(url, headers={"User-Agent": "PhotoLiteFast README demo"}), timeout=90) as response:
                data = response.read()
            if not data.startswith((b"#?RADIANCE", b"#?RGBE")):
                raise ValueError("Unexpected HDR image format")
            target.write_bytes(data)
            return target.name
        except Exception as exc:
            print(f"HDRI download {resolution}: {exc}", flush=True)
    raise RuntimeError("Unable to download the CC0 HDRI")


def click(hwnd, x, y):
    dpi = u.GetDpiForWindow(hwnd) / 96
    p = wt.POINT(round(x*dpi), round(y*dpi))
    u.ClientToScreen(hwnd, c.byref(p))
    u.SetCursorPos(p.x, p.y)
    time.sleep(.15)
    u.mouse_event(2, 0, 0, 0, 0)
    u.mouse_event(4, 0, 0, 0, 0)


def key(vk):
    u.keybd_event(vk, 0, 0, 0)
    u.keybd_event(vk, 0, 2, 0)
    time.sleep(.12)


def select_aces_rec709(hwnd):
    # Display menu: Auto, ACES sRGB, ACES Rec.709, ...
    r = wt.RECT()
    u.GetClientRect(hwnd, c.byref(r))
    width = r.right * 96 / u.GetDpiForWindow(hwnd)
    click(hwnd, width - 141, 22)
    time.sleep(.6)
    key(0x24)  # Home
    key(0x28)
    key(0x28)
    key(0x28)
    key(0x0d)
    time.sleep(2)


def enable_panorama(hwnd):
    select_aces_rec709(hwnd)
    click(hwnd, 418, 22)
    canvas = u.FindWindowExW(hwnd, None, "FotosFastCanvas", None)
    for _ in range(60):
        if u.FindWindowExW(canvas, None, "PhotoLiteFastPanorama", None):
            time.sleep(4)
            key(0xbd)  # wider field of view, avoiding excessive magnification
            time.sleep(2)
            return
        time.sleep(.25)
    raise RuntimeError("360 degree panorama view did not activate")


def enable_contact(hwnd):
    # AOV selector shrinks to make room for the contact sheet button.
    click(hwnd, 274, 22)
    time.sleep(8)
    p = wt.POINT(round(274*u.GetDpiForWindow(hwnd)/96),
                 round(22*u.GetDpiForWindow(hwnd)/96))
    u.ClientToScreen(hwnd, c.byref(p))
    a = np.asarray(ImageGrab.grab(bbox=(p.x-15, p.y-14, p.x+15, p.y+14)).convert("RGB"))
    cyan = (a[:,:,0] < 100) & (a[:,:,1] > 130) & (a[:,:,2] > 150)
    if cyan.sum() < 15:
        raise RuntimeError("Contact sheet icon did not activate")


def capture(hwnd):
    r = wt.RECT()
    if not u.GetWindowRect(hwnd, c.byref(r)):
        raise RuntimeError("Unable to locate app window")
    # Exclude invisible resize borders where Windows exposes desktop pixels.
    frame = wt.RECT()
    try:
        dwm = c.windll.dwmapi
        dwm.DwmGetWindowAttribute.argtypes = [wt.HWND, wt.DWORD, c.c_void_p, wt.DWORD]
        if dwm.DwmGetWindowAttribute(hwnd, 9, c.byref(frame), c.sizeof(frame)) == 0:
            if frame.right > frame.left and frame.bottom > frame.top:
                r = frame
    except (AttributeError, OSError):
        pass
    # Capture the visible desktop pixels, not a recreation of the UI.
    image = ImageGrab.grab(bbox=(r.left, r.top, r.right, r.bottom)).convert("RGB")
    a = np.asarray(image)
    if a.shape[0] < 480 or a.shape[1] < 700 or a.std() < 18:
        raise RuntimeError("Desktop unavailable or screenshot blank")
    return image


def run(exe, filename, output, review=False, panorama=False, contact=False):
    p = subprocess.Popen([str(exe), str(DEMO / filename)], cwd=exe.parent)
    try:
        hwnd = None
        for _ in range(80):
            hwnd = u.FindWindowW("FotosFastMain", "Photo Lite Fast")
            if hwnd:
                break
            if p.poll() is not None:
                raise RuntimeError("Viewer exited before capture")
            time.sleep(.25)
        if not hwnd:
            raise RuntimeError("Viewer window unavailable")
        sw, sh = u.GetSystemMetrics(0), u.GetSystemMetrics(1)
        if sw < 800 or sh < 600:
            raise RuntimeError("Windows runner has no suitable interactive desktop")
        width, height = min(1500, sw - 20), min(960, sh - 70)
        u.ShowWindow(hwnd, 9)
        u.SetWindowPos(hwnd, None, (sw - width) // 2, 8, width, height, 0x40)
        u.SetForegroundWindow(hwnd)
        time.sleep(5)
        if panorama or contact:
            time.sleep(5)
        before = capture(hwnd)
        if review:
            canvas = u.FindWindowExW(hwnd, None, "FotosFastCanvas", None)
            if not canvas:
                raise RuntimeError("Viewer canvas not found")
            u.PostMessageW(canvas, 0x100, ord("M"), 1)
            u.PostMessageW(canvas, 0x101, ord("M"), 0xc0000001)
            time.sleep(2)
        if panorama:
            enable_panorama(hwnd)
        if contact:
            enable_contact(hwnd)
        image = capture(hwnd)
        a = np.asarray(image).astype(np.int16)
        if review:
            pink = (a[:,:,0] > 175) & (a[:,:,2] > 175) & (a[:,:,1] < 125)
            if pink.sum() < 100:
                raise RuntimeError("Review annotations are not visible")
            if np.abs(a - np.asarray(before).astype(np.int16)).mean() < .75:
                raise RuntimeError("Review mode did not visibly open")
        if (panorama or contact) and np.abs(a - np.asarray(before).astype(np.int16)).mean() < 2:
            raise RuntimeError("Feature view did not visibly change")
        image.save(OUT / output, quality=94, subsampling=0)
    finally:
        if p.poll() is None:
            if hwnd:
                u.PostMessageW(hwnd, 0x10, 0, 0)
            try:
                p.wait(timeout=5)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()


if __name__ == "__main__":
    if sys.platform != "win32":
        raise SystemExit("Windows required")
    u.SetProcessDpiAwarenessContext(c.c_void_p(-4))
    OUT.mkdir(parents=True, exist_ok=True)
    demo()
    exe = Path(sys.argv[1]).resolve()
    if "--all" in sys.argv:
        run(exe, "observatory.png", "viewer-observatory.jpg")
        run(exe, "observatory_review.png", "review-observatory.jpg", review=True)
    run(exe, download_hdri(), "hdri-mirrored-hall-rec709.jpg", panorama=True)
    run(exe, "studio_aovs.exr", "exr-contact-sheet.jpg", contact=True)
