"""Capture the actual released Photo Lite Fast GUI on an interactive Windows desktop."""
import ctypes as c
from ctypes import wintypes as wt
import json
from pathlib import Path
import subprocess
import sys
import time

import numpy as np
from PIL import Image, ImageGrab
import OpenEXR

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "docs" / "screenshots"
DEMO = ROOT / "screenshot-demo"
W, H = 1440, 900


def demo():
    """Original procedural lighting study; no external or client artwork."""
    DEMO.mkdir(exist_ok=True)
    x, y = np.meshgrid(np.linspace(-1.6, 1.6, W), np.linspace(1, -1, H))
    ray = np.stack((x, y - 0.13, -np.full_like(x, 2.7)), -1)
    ray /= np.linalg.norm(ray, axis=-1, keepdims=True)
    origin = np.array([0., 1.25, 5.4])
    light = np.array([-0.62, 0.72, 0.31])
    light /= np.linalg.norm(light)
    floor = np.where(ray[:, :, 1] < -0.001, -origin[1] / np.minimum(ray[:, :, 1], -0.001), 1e4)
    depth = floor.copy()
    p = origin + ray * floor[:, :, None]
    sky = np.clip((y + 1) / 2, 0, 1)
    base = np.stack([0.025 + 0.09 * sky, 0.055 + 0.16 * sky, 0.085 + 0.21 * sky], -1)
    checker = ((np.floor(p[:, :, 0] * 0.7) + np.floor(p[:, :, 2] * 0.7)) % 2) * .035
    floor_rgb = (np.exp(-np.abs(p[:, :, 2]) * .035) * (.11 + checker))[:, :, None] * np.array([.80, .94, 1.12])
    spheres = [((-1.35, .72, -.15), .72, (.12, .50, .72)),
               ((.05, 1.04, -.65), 1.04, (.67, .26, .095)),
               ((1.48, .61, .05), .61, (.60, .66, .70))]
    for center, radius, _ in spheres:
        cx, cy, cz = center
        shadow = np.exp(-((p[:, :, 0] - cx - .48)**2 / (radius * .95)**2 +
                          (p[:, :, 2] - cz + .35)**2 / (radius * .65)**2))
        floor_rgb *= (1 - .66 * shadow[:, :, None])
    img = np.where((floor < 1e3)[:, :, None], floor_rgb, base)
    for center, radius, color in spheres:
        cen = np.array(center)
        oc = origin - cen
        b = np.sum(ray * oc, -1)
        disc = b*b - (oc @ oc - radius*radius)
        t = -b - np.sqrt(np.maximum(disc, 0))
        hit = (disc > 0) & (t > 0) & (t < depth)
        n = (origin + ray * t[:, :, None] - cen) / radius
        diffuse = np.clip(np.sum(n * light, -1), 0, 1)
        half = light - ray
        half /= np.linalg.norm(half, axis=-1, keepdims=True)
        spec = np.clip(np.sum(n * half, -1), 0, 1)**28
        rim = (1 - np.clip(np.sum(n * -ray, -1), 0, 1))**3
        shade = np.asarray(color) * (.17 + diffuse[:, :, None] * 1.55) + spec[:, :, None] * 1.9 + rim[:, :, None] * np.array([.10, .18, .26])
        img[hit] = shade[hit]
        depth[hit] = t[hit]
    img *= (1 - .19 * np.clip((x*x / 2.56 + y*y) / 2, 0, 1))[:, :, None]
    rgb = np.uint8(np.clip((img / (1 + .45 * img))**(1 / 2.2), 0, 1) * 255)
    for name in ("lighting_study.png", "lighting_review.png"):
        Image.fromarray(rgb).save(DEMO / name)
    with OpenEXR.File({"compression": OpenEXR.ZIP_COMPRESSION,
                       "colorInteropID": "lin_rec709_scene"},
                      {k: img[:, :, i].astype(np.float16) for i, k in enumerate("RGB")}) as f:
        f.write(str(DEMO / "lighting_study.exr"))
    pink = 0xff29ff
    yellow = 0x26eaff
    def mark(kind, pts, color, **kwargs):
        return dict(kind=kind, points=[dict(X=x, Y=y) for x, y in pts],
                    color=color, width=6, **kwargs)
    marks = [
        mark("ellipse", [(395, 175), (1030, 715)], pink),
        mark("arrow", [(1160, 130), (1080, 215), (990, 325)], yellow),
        mark("text", [(980, 80)], yellow, text="Soften highlight", font_size=35),
        mark("pin", [(382, 170)], pink, number=1, font_size=38),
        mark("text", [(390, 104)], pink, text="Check edge light", font_size=36),
        mark("arrow", [(500, 790), (550, 755), (705, 725)], yellow),
        mark("text", [(280, 810)], yellow, text="Refine contact shadow", font_size=32),
    ]
    (DEMO / "lighting_review.png.review.json").write_text(json.dumps({"version": 1, "marks": marks}), encoding="utf-8")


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


def capture(hwnd):
    r = wt.RECT()
    if not u.GetWindowRect(hwnd, c.byref(r)):
        raise RuntimeError("Unable to locate app window")
    # Capture the visible desktop pixels, not a recreation of the UI.
    image = ImageGrab.grab(bbox=(r.left, r.top, r.right, r.bottom)).convert("RGB")
    a = np.asarray(image)
    if a.shape[0] < 480 or a.shape[1] < 700 or a.std() < 18:
        raise RuntimeError("Desktop unavailable or screenshot blank")
    return image


def run(exe, filename, output, review=False):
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
        before = capture(hwnd)
        if review:
            canvas = u.FindWindowExW(hwnd, None, "FotosFastCanvas", None)
            if not canvas:
                raise RuntimeError("Viewer canvas not found")
            u.PostMessageW(canvas, 0x100, ord("M"), 1)
            u.PostMessageW(canvas, 0x101, ord("M"), 0xc0000001)
            time.sleep(2)
        image = capture(hwnd)
        a = np.asarray(image).astype(np.int16)
        if review:
            pink = (a[:,:,0] > 175) & (a[:,:,2] > 175) & (a[:,:,1] < 125)
            if pink.sum() < 100:
                raise RuntimeError("Review annotations are not visible")
            if np.abs(a - np.asarray(before).astype(np.int16)).mean() < .75:
                raise RuntimeError("Review mode did not visibly open")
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
    run(exe, "lighting_study.png", "viewer.jpg")
    run(exe, "lighting_study.exr", "hdr-exr.jpg")
    run(exe, "lighting_review.png", "review-mode.jpg", review=True)
