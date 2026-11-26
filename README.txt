PHOTO LITE FAST 14.0 — VFX REVIEW
Native portable Windows 10/11 x64 viewer. No install, browser, account,
network service, external runtime or bundled Electron.

VIEWER
Open an image by drop, Ctrl+O, or pass its path from XYplorer.
Left/Right or PgUp/PgDn: previous/next. Home/End: first/last.
Wheel: zoom at pointer; +/-: zoom at center; 0: reset; F: toggle Fit;
H (viewer mode): Fit OFF, no upscaling; 1 or Ctrl+1: toggle 1:1.
Left/middle drag: pan. F11 or double-click: fullscreen. Ctrl+C: copy clean image.

REVIEW
M or Review button: enter/exit the floating editor (off by default).
Saved reviews are shown automatically as a read-only overlay; Shift+M hides/shows
annotations without entering the editor. Right-click: Auto-show saved reviews.
Centered tools: H Hand, V Selection, R Rectangle, O Ellipse, A Arrow, L Line,
B Freehand, T Text, N Numbered note, X Eraser (drag to erase; one undo step).
Middle button or Space+left drag pans in Review. Wheel still zooms.
Select an annotation to move it, drag four corner handles to resize it,
or drag line/arrow endpoints. Shift preserves aspect ratio for corner resizing,
constrains lines to 45-degree angles, and constrains new boxes/ellipses to squares/circles.
Select a line, arrow or freehand stroke then A or Convert line/arrow to toggle a
straight arrow/line. Double-click a text or numbered note or select it and press
Enter to edit in place; Ctrl+Enter or click away commits; Escape cancels.
Left property panel: eight stroke colors, widths 2/4/8, font size S/M/L.
Bottom right panel: Undo, Redo, Clear all, Save, Copy annotated image, PNG, JPG, JPG 4K.
Delete: remove selected annotation. Clear all affects current frame, undoable.
Ctrl+Z Undo; Ctrl+Y or Ctrl+Shift+Z Redo. Escape cancels drawing or exits Review.
Ctrl+S saves editable notes beside image as image.ext.review.json (compatible with v4/5).
Notes are retained per frame during navigation; unsaved edits prompt on normal close.
Ctrl+E opens an export format menu; original never modified.
Ctrl+Shift+C copies annotated frame; Ctrl+C copies clean frame.

Graphics: WIC decoding and cached previews, Direct2D/DirectWrite render.
Freehand uses independently implemented position stabilization, cubic interpolation,
speed-derived width variation, rounded caps and filled antialiased outlines.
Completed ink outlines are cached and reused; original image coordinates used
for viewport and export. GDI+ provides native vector icons and overlay fallback.
This is an independent native implementation inspired by Excalidraw's UI and
vector editing model (https://github.com/excalidraw/excalidraw), not its React,
Rough.js or Perfect Freehand engine. No Excalidraw file interoperability.
The graphics and interaction implementation is not identical to Excalidraw.
Export: 8-bit RGBA PNG, not a color-managed VFX interchange format; full size up
to 100 MP. Animated/multipage images: first frame/page. Codec support depends
on installed Windows codecs. EXR/DPX not built in.

Build: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast13.exe .
Unit tests (portable model): go test ./...
Cross-compiled Windows binary; GUI, clipboard, export and performance must still
be verified on Windows. Unsigned executable may trigger SmartScreen.

VERSION 7.0 REVIEW CHANGES
V / Selection: drag on empty canvas to select all annotations touched by the marquee.
Shift+click toggles individual objects; Shift+drag adds to the selection.
Ctrl+A selects all marks in Review (when not typing). Move the selection by
dragging inside its bounding rectangle. Delete and property changes apply to
the group; group edits can be undone in one step. Individual handles remain.
T+click, or double-click empty image with Selection active, creates text.
Text is rendered on the frame in its final color and font, without any visible
edit box; keyboard input is handled by an off-screen native Windows edit
control. Click or drag on the text to place the caret or select characters;
double-click a word. Enter creates a new line; Ctrl+Enter or click outside
commits; Escape cancels. Deleting all text in an existing note removes it.
Numbered pins use DirectWrite glyph overhangs for optical centering on the
accelerated renderer. Freehand uses stronger smoothing, simulated pressure
and a closed quadratic outline rendered as cubic Beziers; it is an independent
implementation inspired by Perfect Freehand, not the original JS engine.
Portable unit tests cover marquee intersection, group move/delete/undo and
closed ink contours. Windows GUI, text editing, pin rendering and export
remain untested in a live Windows session.

VERSION 8.0 REVIEW CHANGES
Selection marquee: touching a visible stroke selects it, in either drag
direction; no need to enclose the entire annotation. Text/pins use their bounds.
Group count and Delete button have independent areas in the left panel.
Arrow (A): drag to create a straight arrow, then drag the circular middle
handle to make a smooth curve. Each of the three points is editable.
The left properties panel provides Start and End arrowhead menus (None, Arrow,
Triangle, Open triangle, Dot, Circle, Bar, Diamond), Swap ends, Straighten
and Delete. Tips and curve geometry persist in editable notes and exports;
older notes without tips default to a normal arrowhead at the end.
Numbered notes use glyph bounds and an optical adjustment for digit 1.
Windows appearance and GUI interactions have not been visually tested.

VERSION 9.0 EXPORT AND ICON
Ctrl+E or Export opens a menu: PNG — Original resolution; JPG — Original
resolution; JPG — Max 3840 x 2160. JPEG quality 92, with transparency flattened
against black. The limited JPEG never enlarges an image and preserves aspect
ratio within integer pixel rounding. WIC Fant resamples the background to the
exact target size; vector annotations are rendered at the final output size.
PNG and original-resolution JPG retain the existing 100 MP full-decode limit.
The limited JPEG can avoid allocating a full-size decoded frame, depending on
codec. All output is 8-bit; no source color profile or EXIF metadata is preserved.
Default filenames: image_review.png, image_review.jpg, image_review_4k.jpg.
New approved cyan app icon includes 16/24/32/48/64/128/256 px resources.
Rebuild icon resources with Python/Pillow and clang (make_icon.py); prebuilt
resource.syso is included for ordinary Go builds. Tests cover fit dimensions,
PNG alpha and both JPEG presets. Windows GUI and WIC/D2D export remain untested.

VERSION 10.0 DIRECT EXPORT AND ALPHA ICON
The three cyan-outline buttons PNG, JPG and JPG 4K skip the format picker and
open the appropriate Save dialog immediately. Ctrl+E retains the format picker.
All existing export limits, quality, and original-image protection remain.
The icon is a vector reconstruction of the approved double-outline mockup,
with transparent background and minimal padding. The 16 px resource is
optically simplified for legibility. SVG sources and PNGs are included.
The 16 model tests and Windows x64 cross-build pass; Windows visual testing
of buttons, taskbar icon and export dialogs is still required.

VERSION 11.0 RECENT DOCUMENTS PRIVACY
Open and Save As use OFN_DONTADDTORECENT to suppress adding selected files
to Windows Recent Documents. No INI or new persistent application settings.
All other viewer and review behavior is unchanged. Windows and third-party
programs can still record usage or dialog state independently.

VERSION 12.0 PORTABLE WINDOW PLACEMENT
The only new persistent application setting is PhotoLiteFast.window.json,
created beside the executable. It contains the last normal window rectangle,
monitor device name, monitor work area, DPI and maximized flag. It never stores
image paths, recent documents, annotations, or other preferences. No INI,
registry settings or AppData fallback. Saves only changed placement after a
move/resize settles (or at the end of a move/resize or accepted close).
Minimized and F11 fullscreen states are not restored; the last normal or
maximized placement is used. If the display is unavailable, restore on the
primary display, fitting the work area. Resolution/DPI changes are accommodated.
Delete the JSON to reset placement. A read-only executable folder prevents
saving, but viewing still works. Existing Recent Documents suppression remains.
22 model tests pass and Windows x64 cross-build succeeds. Windows GUI and
physical multi-monitor behavior have not been tested here.

VERSION 13.0 REVIEW CLEANUP AND UI FLICKER
Saving a review with zero marks removes its .review.json sidecar instead of
writing an empty JSON. Clear all remains undoable and does not delete until
Save (Ctrl+S or the Save button) or an accepted save on close. Deleting the
last annotation through other tools follows the same rule. Existing empty
sidecars can be removed with Save; the original image is never changed.
If removal fails, the save reports an error and pending edits remain dirty.
Top/bottom chrome and floating review panels use GDI offscreen composition
and one BitBlt per surface. Hover invalidates affected controls/panels and
status text only, with mouse-leave tracking, not the image canvas. The native
Direct2D image renderer, decoding, cache and preloading are unchanged.
26 model tests pass and Windows x64 cross-build succeeds. UI flicker and
actual Windows file permissions still require live Windows verification.

VERSION 14.0 AUTOMATIC REVIEW VISIBILITY
Auto-show saved reviews is enabled on launch, including folder navigation.
Existing nonempty .review.json sidecars appear without opening editing tools.
Shift+M / Show annotations hides or reveals the current image; the next image
uses the auto-show setting. M still enters/exits the editor. Manual editing
mode stays active across images as in previous versions. Right-click and
uncheck Auto-show saved reviews to disable automatic overlays for this session.
No new persistent preferences, INI or registry settings. A single background
worker reads and validates sidecars; pending requests are coalesced and stale
results discarded. Image decoding, caching, zoom and export remain unchanged.
Windows GUI testing remains required.
