"""Apply exactly the startup instrumentation hooks to the stable baseline."""
from pathlib import Path
import sys

p = Path(sys.argv[1]) / "main.go"
s = p.read_text(encoding="utf-8")
edits = [
  [
    "\tstartIcons()\n",
    "\tstartStartupTrace()\n\tstartupMark(\"main\")\n\tstartIcons()\n\tstartupMark(\"icons\")\n"
  ],
  [
    "\tif p := user.NewProc(\"SetProcessDpiAwarenessContext\");",
    "\tstartupMark(\"com\")\n\tif p := user.NewProc(\"SetProcessDpiAwarenessContext\");"
  ],
  [
    "\tstartupCanvasBrush = call(gdi, \"CreateSolidBrush\", rgb(19, 19, 19))\n",
    "\tstartupCanvasBrush = call(gdi, \"CreateSolidBrush\", rgb(19, 19, 19))\n\tstartupMark(\"fonts_and_brushes\")\n"
  ],
  [
    "\thwnd = call(user, \"CreateWindowExW\", 0, u(\"FotosFastMain\")",
    "\tstartupMark(\"classes\")\n\thwnd = call(user, \"CreateWindowExW\", 0, u(\"FotosFastMain\")"
  ],
  [
    "\tinitReviewPanels()\n",
    "\tstartupMark(\"native_windows\")\n\tinitReviewPanels()\n\tstartupMark(\"review_panels\")\n"
  ],
  [
    "\tshow := restoreInitialWindow(hwnd)\n",
    "\tshow := restoreInitialWindow(hwnd)\n\tstartupMark(\"restored_window\")\n"
  ],
  [
    "\tstartupPainting = false\n",
    "\tstartupPainting = false\n\tstartupMark(\"initial_window_painted\")\n\tif len(os.Args)==1 {startupFlush()}\n"
  ],
  [
    "\t\topenPath(os.Args[1])\n",
    "\t\tstartupMark(\"initial_open_begin\")\n\t\topenPath(os.Args[1])\n\t\tstartupMark(\"initial_open_dispatched\")\n"
  ],
  [
    "\t\t\t\tdisplayed = current\n\t\t\t\tif isHDR(current) {",
    "\t\t\t\tdisplayed = current\n\t\t\t\tstartupMark(\"first_decode_ready\")\n\t\t\t\tif isHDR(current) {"
  ],
  [
    "\t\tif !panoramaActive() {\n\t\t\tpaintStartupBackground(h, dc, startupCanvasBrush)\n\t\t\tif !renderGPU() {renderCPU(dc)}\n\t\t}\n\t\tcall(user, \"EndPaint\", h, ptr(&ps))\n",
    "\t\tdrawn:=false\n\t\tif !panoramaActive() {\n\t\t\tpaintStartupBackground(h, dc, startupCanvasBrush)\n\t\t\tdrawn=renderGPU()\n\t\t\tif !drawn {drawn=renderCPU(dc)}\n\t\t}\n\t\tcall(user, \"EndPaint\", h, ptr(&ps))\n\t\t// The regular paint path does not inspect the cache a second time.\n\t\tif drawn&&startupTracePath!=\"\"&&!startupTraceFlushed {\n\t\t\tq,p:=visible()\n\t\t\tif p!=nil&&q.path==current {\n\t\t\t\tstartupMark(\"first_image_drawn\")\n\t\t\t\tstartupFlush()\n\t\t\t}\n\t\t}\n"
  ],
  [
    "func renderCPU(dc uintptr) {",
    "func renderCPU(dc uintptr) bool {"
  ],
  [
    "\t\ttext(dc, R(0, ch/2, cw, S(30)), sub, muted, font, 1)\n\t\treturn\n",
    "\t\ttext(dc, R(0, ch/2, cw, S(30)), sub, muted, font, 1)\n\t\treturn false\n"
  ],
  [
    "\tcall(gdi, \"StretchDIBits\", dc, n(int(d.L)),",
    "\tblit:=call(gdi, \"StretchDIBits\", dc, n(int(d.L)),"
  ],
  [
    "\t\tshutting = true\n\t\tcloseContact()",
    "\t\tstartupFlush()\n\t\tshutting = true\n\t\tcloseContact()"
  ]
]
for old, new in edits:
    if s.count(old) != 1:
        raise RuntimeError(f"Baseline instrumentation anchor mismatch: {old!r}")
    s = s.replace(old, new, 1)
i = s.index("func resizeCanvas()")
close = s.rindex("\n}", 0, i)
assert close > s.index("func renderCPU(")
s = s[:close] + "\n\treturn int32(blit)!=0 && int32(blit)!=-1" + s[close:]
p.write_text(s, encoding="utf-8")
