V0.42.7 — HEIF / HEIC IMAGE QUALITY
- Remove the temporary embedded HEIF/HEIC thumbnail. The first visible image uses the normal viewer decode and preview quality.
- Keep early decoding, overlapped graphics initialization and the short HEIF-only loading-message grace period; other formats are unchanged.

V0.42.6 — FIRST HEIF / HEIC PREVIEW
- Open the first HEIF or HEIC with early decoding and overlap graphics initialization. Show a compatible embedded thumbnail when available, then replace it with the normal image.
- Short, non-blocking loading-message grace period for the first HEIF/HEIC. Temporary thumbnails are never used for review, sampling or export.

V0.42.5 — ROTATED JPEG LOADING
- Scale decoded previews before applying EXIF turns and mirrors. Avoid rotating the compressed source through the Windows decoder.
- Before replacing the original, reopen the temporary image with the viewer decoder and check dimensions. Reuse this preview after saving.

V0.42.4 — NUMPAD AND TRANSFORMS
- With Num Lock on in the 2D viewer: 7/9 rotate left/right, 8 flips vertically, 4 flips horizontally, 6 rotates 180 degrees, 5 resets orientation and zoom.
- 1 Fit, 2 Fill, 3 actual size, 0 fullscreen, decimal center, +/- zoom. Numpad Enter confirms before saving an eligible JPG or PNG.
- Right-click > Transform. Mirrors and turns are applied in screen order and carried into Review and export.

V0.42.3 — ROTATION SHORTCUTS AND METADATA
- Ctrl+R rotates clockwise; Ctrl+Shift+R rotates counterclockwise in normal viewing mode.
- Save JPEG rotation by changing EXIF orientation without recompression. Readers ignoring EXIF will show the original pixels.
- PNG rotation retains supported text, EXIF, color profiles and resolution. Unsupported metadata layouts, animation and non-upright PNG EXIF are protected. Review Export creates a separate rendered image.

V0.42.2 — ROTATION IN REVIEW AND EXPORT
- Remember turns per image during this session. Review and annotated exports follow the visible rotation.
- In normal viewing mode, the disk icon beside the rotation arrows confirms replacement of a rotated JPG or PNG. JPEG is recompressed; metadata may be lost. No automatic backup.
- Files with review notes and animated, EXIF or ICC PNGs are protected. Use Export for a separate rotated copy.

V0.42.1 — ROTATE VIEW AND WHEEL NAVIGATION
- Turn the view 90 degrees left or right beside the zoom controls. Opening another file or entering Review resets orientation. Source files and exports stay unchanged.
- Right-click to enable mouse wheel navigation between images. Off by default; Ctrl+wheel zooms. Saved in portable window settings.

V0.42.0 — DPX/CINEON, TGA, PSD AND DDS
- New: DPX and Cineon (8/10/12/16-bit, filled and packed). Log scans open through the ACES ADX10 input transform (the ADX10_to_ACES2065-1 transform used by OpenColorIO) with ACES Rec.709 as the default display; Raw shows the log values. Linear and video DPX are decoded to linear Rec.709.
- New Input profile: ADX10 (Cineon log). DPX/Cineon keep their own Input/Display settings, separate from EXR and HDR.
- New: TGA (uncompressed and RLE, true-color, color-mapped and grayscale, with alpha). Files that declare an empty alpha channel are shown opaque.
- New: PSD and PSB flattened composite (RGB or grayscale, 8/16-bit). Needs "Maximize compatibility"; transparency is used only when Photoshop marks it.
- New: DDS through the Windows WIC codec.
- Faster first frame for TIFF, WebP, BMP, GIF, ICO, HEIC/HEIF, AVIF, JXR, TGA, PSD and DDS when opening from the command line, double click or a drop on the empty viewer (same early decode as PNG/JPEG). PNG, JPEG and EXR are unchanged.

V0.41.7 — DASHED LINES, DASHED ARROWS AND SMOOTH FREEHAND
- Review: new Dashed arrow (Shift+A) and Dashed line (Shift+L) tools, placed below Arrow and Line. Dashes scale with the stroke width, always start and end with a dash, and arrowheads stay solid. Curved dashed arrows are supported.
- Review: new Smooth freehand (S) and Smooth dashed freehand (Shift+S) tools. A light stabilizer ignores hand jitter while drawing, and the stroke becomes a clean curve on release.
- Dashed and smooth annotations are saved in the review file and work with selection, move, resize, eraser, undo, copy and export.
- Refined app icon: wider photo frame, VFX Explorer proportions for the peak, sun and pencil. Outline widths unchanged.

V0.41.6 — REFINED APP ICON
- Widen the photo frame to the VFX Explorer folder width and rebalance the landscape, sun and pencil inside it.
- Redraw the smaller mountain with symmetric slopes. Outline widths are unchanged. No changes to the viewer or image decoding.

V0.41.5 — FULL-CANVAS APP ICON
- Enlarge the app icon to fill the canvas in the same proportions as VFX Explorer: the photo frame rises to the folder tab height and the pencil tip reaches the folder baseline.
- Keep every outline width unchanged; the landscape and sun keep one frame-stroke of clearance. No changes to the viewer or image decoding.

V0.41.4 — AUTOMATIC UPDATE BACKUP CLEANUP
- Retain only the latest successful update backup for manual recovery; automatically remove older completed backups after a successful restart or in the background after startup.
- Preserve incomplete updates, unknown or redirected files, preferences and review data. Cleanup never blocks initial window painting and does not change the update rollback policy.

V0.41.3 — SIMPLIFIED APP ICON
- Refine the app icon with a single rounded cyan photo frame, gold landscape and transparent pencil cutout. Remove the outer focus markers for improved legibility at taskbar sizes.
- Match the VFX Explorer frame stroke and corner geometry. No changes to the viewer or image decoding.

V0.41.2 — NEW APP ICON
- Updated the Photo Lite Fast icon to the approved cyan and gold design, matching the VFX Explorer and 3D Lite Fast family.
- Regenerated transparent Windows icon resources at 16, 24, 32, 48, 64, 128 and 256 pixels. No changes to viewer functionality or performance.

V0.41.1 — FASTER IMAGE OPENING AND ESC TO CLOSE
- Start PNG/JPEG decoding while the native window initializes or when dropped onto the empty viewer, avoiding redundant synchronous path checks.
- Prepare the graphics target in parallel with decoding and avoid flashing the loading label for quick drops across image formats.
- Press Esc to close the application in 2D, fullscreen, 360°, contact sheet or Review, using the normal close and unsaved-review safeguards. Use the respective view controls to return to 2D.
- Preserve native HDR/EXR decoding and color, multichannel performance, image quality and keyboard navigation.

V0.41.0 — FASTER EXR MULTICHANNEL AND STARTUP
- Faster EXR decoding with bounded parallel OpenEXRCore chunk processing and reusable decoder pipelines.
- Automatically select the decoder for large multichannel EXRs, retaining the native fallback.
- Decode multiple AOVs in a single pass for faster contact sheets; reuse cached AOV data and avoid redundant reads.
- Defer unused Review and graphics initialization to reduce startup time and memory.
- Preserve existing image quality, color transforms, portable updates and 360° viewer behavior.

V0.40.0 — PORTABLE IN-APP UPDATES
- Check for stable updates directly from the context menu using the official GitHub releases.
- Enable optional daily update checks; disabled by default and scheduled after startup.
- Display the installed version, available version and release notes before downloading.
- Verify the official portable ZIP size, SHA-256 and permitted package paths.
- Update the executable and bundled libraries after the viewer closes, with backups and rollback on replacement failure.
- Preserve portable preferences and review files, and reopen the current image after updating.

V0.39.0 — EXR MULTICHANNEL CONTACT SHEET
- View multichannel EXR AOVs in an on-demand contact sheet within the existing viewport.
- Toggle the mode using the new antialiased grid icon; Esc returns to the normal viewer.
- Select a pass by clicking its thumbnail; use the page controls or mouse wheel to browse.
- Generate thumbnails progressively in a separate single-flight worker, only when requested.
- Limit thumbnails to 384 pixels and 12 passes per page; release the page cache on exit.
- Reuse the existing exposure, gamma, saturation, input and display controls without rereading cached source thumbnails.

V0.38.0 — INTEGRATED HDRI 360° VIEWER
- View 2:1 equirectangular HDR and EXR environments in an interactive spherical viewport.
- Toggle the panorama using the antialiased globe icon or context menu; Esc restores the original 2D view.
- Drag to look around, scroll to adjust the field of view and double-click the middle button to reset the camera.
- Reuse the existing exposure, gamma, saturation, input and display controls in panorama mode.
- Initialize OpenGL only when requested, repaint on demand and release panorama textures and context on exit.
- Keep the portable package free of new third-party dependencies; limit panorama textures to 4096 × 2048.

V0.37.0 — EXR OVERSCAN, REVIEW CROP AND VFX NAVIGATION
- Respect OpenEXR Display Window and Data Window, including offset and overscan pixels.
- Toggle overscan with O or the footer button without changing the zoom or image framing; show a thin display frame and window dimensions.
- Export PNG, JPG and bounded 4K JPG without requiring annotations.
- Add session-local, non-destructive review crop (K), adjustable handles, Apply and Reset crop.
- Enable free pan with middle or right mouse drag; double middle click centers without changing zoom. Toggle free pan in the context menu.
- Simplify the color context menu and refine footer metadata spacing and contrast.

V0.36.2 — DARK STARTUP WITHOUT WHITE FLASH
- Initialize the existing dark backgrounds before the first visible paint.
- Preserve the native title bar, colors, rendering and navigation.
- Keep the first paint immediate, without waiting for image loading or adding startup delays.

V0.36.1 — PORTABLE ZIP FOLDER
- Package the portable application in a single PhotoLiteFast folder inside the ZIP.
- Verify the archive layout, executable, OpenEXR DLL and licenses before publication.
- No changes to viewer behavior or the network delete fix.

V0.36.0 — NETWORK DELETE AND SEMANTIC VERSIONING
- On NAS, mapped network drives and UNC paths, ask for confirmation before permanent deletion.
- Keep local Delete instant and recycle-only, with no confirmation.
- Verify the network file is gone before advancing; report errors without silently losing the image from navigation.
- Delete the matching review JSON only after the image deletion succeeds, with file identity checks.
- Adopt MAJOR.MINOR.PATCH versioning; 0.36.0 succeeds the legacy 35.0 development release.
- Keep older releases and tags unchanged. Synchronize About, Windows file metadata, manifest and portable ZIP from VERSION.

V35 — STABLE EXECUTABLE NAME AND WINDOWS VERSION METADATA
- Use PhotoLiteFast.exe inside the versioned Windows x64 portable ZIP.
- Add Windows file and product version information, description, developer credit and original filename.
- Synchronize the executable metadata, manifest, About dialog and release packaging from VERSION.
- No changes to the viewer, title-bar layout, color management or Review.

V34 — CENTERED FILENAME IN NATIVE TITLE BAR
- Keep Photo Lite Fast on the left and center the filename and extension.
- Remove the title flicker caused by displaying the filename at the left first.
- Preserve the original native Windows title bar, caption buttons and focus behavior.
- Update the lightweight transparent label only on relevant window and file events; no external launcher or polling.

V33 — NATIVE TITLE CENTERING FIX
- Replace leading whitespace with a non-whitespace blank Unicode character.
- Keep centering available when caption geometry or font queries fail.
- Preserve native window frame, controls, colors and focus behavior.

V32 — NATIVE FILENAME TITLE ALIGNMENT
- Approximate filename centering using measured spacing in the native title string.
- No custom caption drawing, window styles, color or focus changes.
- Fall back to the unpadded filename if metrics are unavailable or space is insufficient.

V31 — RESTORE NATIVE WINDOW CHROME
- Restore v25/v26 native dark title bar, focus behavior, caption buttons,
  resizing and fullscreen geometry. Remove the custom caption.
- The filename returns to the native left-aligned title.
- Preserve v26 EXR/HDR color metadata and decoder improvements.

V26 — FORMAT-AWARE COLOR METADATA
- EXR default: ACES Rec.709 display, ACEScg assumed input if no reliable
  pixel encoding metadata is present. Radiance HDR default: sRGB display,
  Linear sRGB assumed input. Auto display follows the format.
- Both EXR decoders and HDR use deterministic metadata resolution:
  supported colorInteropID, recognized chromaticities, direct file encoding
  tags, then ACES container flag. Conflicts are visible in the status details.
  Equally ranked conflicting tags use the format fallback; manual input
  is available. FilmLight camera/working/viewing and Nuke input history
  are not treated as pixel encoding. Genuine AP0 remains ACES2065-1.
- EXR and HDR keep separate session color settings, including manual overrides.
- No change to the ACES transform, GPU renderer or Review.

V25 — ABOUT
- Right-click > About Photo Lite Fast: version and credit by Javi Bravo.
- Optional browser link to the official Photo Lite Fast GitHub repository.
- No changes to rendering, image navigation, review or persistence.

V24 — REVIEW POLISH
- Freehand: denser mouse samples, corner-aware filtering, smoother pressure
  simulation, curved outline and conservative final simplification.
- Eraser (X): native circular cursor, swept-path hit testing; touched objects
  fade during the gesture and are removed on release. Esc cancels. Stroke mode
  splits freehand strokes; other objects are still removed whole. One Undo per
  gesture. No extra disk files or settings.
- Select a text or numbered note (or use T / N): Clean (Segoe UI), Hand
  (Segoe Print), Script (Segoe Script). Fonts supplied by Windows, not bundled.
  Font choice is saved per annotation, including in-place edit and export.
- Numbered markers: Solid / Ring, independent Fill palette, contrast-aware
  bold numerals, optical ink-bounds centering and S/M/L sizes.
- Notes panel > Presets: Comp, Paint, Tracking, Cleanup, Extend. Presets set
  color, stroke, text size, font and tool for the next mark.
- Existing version-1 review JSON remains readable; additional optional fields
  font, pin_style and pin_fill are ignored by old builds (old builds may lose
  those properties when re-saving). Clear All and dirty-state semantics retained.
- 73 Linux core unit tests passed and Windows x64 EXE and test binary compiled.
  Native Windows visual and interaction validation is still pending. This is a
  native implementation inspired by Excalidraw, not its original brush engine.

V23 — REVIEW SAVE STATE FIX
- Compare changes to last saved or loaded annotation content.
- New review cleared to empty does not prompt on exit. Clearing a saved
  review still requires Save to remove its sidecar. Undo/Redo back to the
  saved state is clean. No new settings or files.

V22 — COMPACT UNIFIED VIEWER (supersedes earlier layout descriptions below)
- One compact UI for all formats. JPEG/PNG/TIFF/other standard images and RAW
  previews do not show exposure, gamma, saturation, Input, Display or AOV.
- EXR/HDR: short centered scales, Display in top bar, Input and detection status
  in footer. Layout adapts to available logical window width.
- RGBA solo keys R/G/B/A and C return to RGB on all supported image formats
  outside Review. Pixel Inspector works on ordinary decoded 8-bit WIC pixels
  and original floating-point HDR values; preview indicator for downsampled data.
- Fit, Fill, 1:1 and floating compact zoom controls in both formats.
- Review: left vertical tools, right scrollable annotation list and contextual
  property panel, compact top utilities. Click list entries to select, double-click
  text entries to edit. PNG/JPG/JPG 4K exports remain independent buttons.
- Preserves JSON schema, automatic saved review visibility, window-state file,
  safe recycle, graphics acceleration, optional OpenEXRCore DLLs, and RAW preview
  limitations. No added runtime dependencies or persistent settings.
- The design mockup's independent visibility per annotation, opacity control,
  notes tab and histogram are not implemented in this revision.
- Linux core tests and Windows x64 cross-compilation performed; Windows visual
  validation and measured interaction latency remain pending.

PHOTO LITE FAST 25.0 — VFX REVIEW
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
Centered tools: H Hand, V Selection, R Rectangle, O Ellipse, A Arrow,
Shift+A Dashed arrow, L Line, Shift+L Dashed line, B Freehand, S Smooth freehand,
Shift+S Smooth dashed freehand, T Text, N Numbered note, X Eraser (drag to erase;
one undo step). Smooth freehand trails the cursor slightly to ignore hand jitter
and is turned into a clean curve on release. Dashed lines and arrows always start
and end with a dash; arrowheads stay solid.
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
on installed Windows codecs, except the built-in readers: EXR/HDR, DPX/Cineon
(log scans shown through the ACES ADX10 input), TGA and the PSD/PSB composite
(needs "Maximize compatibility").

Build: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast16.exe .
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

VERSION 15.0 COPY AND RECYCLE
Delete in viewer mode copies the clean image at original resolution to the
Windows clipboard before moving the original file to the Recycle Bin. No
confirmation; repeated keydown is ignored. If copying fails or recycling
is unavailable, the original is kept. The .review.json is left intact.
Unsaved reviews must be saved first. Review mode retains annotation Delete.
Windows shell operation and clipboard require real Windows validation.

VERSION 16.0 INSTANT DELETE
Delete in viewer mode immediately removes the current image from the navigation
list and advances to the next image (previous at the end), or restores the
original empty-state screen. No clipboard copy, confirmation, or image decode
is required. A serialized background worker recycles the original and matching
.review.json, if present. If recycling fails, the image is restored to the list
when still present and an error is shown. A failed image operation leaves the
sidecar untouched. If the image succeeds but the sidecar fails, an error is
shown; there is no permanent-delete fallback. Pending file operations finish
before normal close. Review mode still uses Delete to remove annotations.

VERSION 17.0 — HDR / EXR / RAW PREVIEW
The existing native Win32/Direct2D viewer is written in Go; it has not been
rewritten in C++. The standard EXE adds independent scene-linear float32
readers for scanline OpenEXR (NONE, RLE, ZIPS, ZIP) and Radiance RGBE HDR.
Both HALF and FLOAT EXR channels, named RGB layers and scalar channels work.
The EXR data window is the displayed image; deep data and subsampled display
channels are not supported. Maximum full-resolution float data: 34 million
pixels (larger inputs use a preview; full-resolution export may be unavailable).
Auto input: chromaticities / ACES container flag when available; EXR without
metadata assumes ACEScg, HDR without metadata assumes Linear sRGB. Manual
input settings override the assumption. Color settings are session-wide.
Color button (only EXR/HDR): input, sRGB/Rec.709/Filmic/Raw viewer process,
exposure, gamma, RGB/A channels, AOV/layer, pixel inspector. [ and ] adjust
exposure in half-stop increments, backslash resets exposure and gamma.
Pixel inspector reads source samples (preview samples identified as such).
Filmic is a simple luminance tone map, NOT ACES RRT/ODT. The AP0/AP1 conversion
uses matrices to linear Rec.709; display mapping runs asynchronously on CPU
and the existing Direct2D GPU renders the 8-bit display texture. This is not
an HDR10/PQ monitor output or OCIO. Reviews export the active display process,
not the original scene-linear float data. PNG/JPG/JPG 4K remain unchanged.
RAW: Windows WIC codec first, otherwise largest valid embedded JPEG found in
first 128 MiB. Not a full RAW processor; fallback dimensions are JPEG preview
dimensions. No guarantee for each camera or RAW format. No LibRaw included.
EXR Core optional pack: place the supplied OpenEXRCore 3.5.2 DLL and matching
VC runtime DLLs next to the EXE. Loaded lazily for files not handled by the
built-in reader. Bridge targets PIZ/PXR24/B44/B44A/DWAA/DWAB, flat tiled and
multipart EXR; this Windows bridge is experimental and not runtime-tested.
No new persistent app settings, no disk cache or automatic network access.

Validation: 43 portable Go tests pass, including independent OpenCV-generated
float/half EXR fixtures for NONE/RLE/ZIPS/ZIP and Radiance HDR. Windows x64
cross-build passed; no Windows session was available for UI, codec DLL,
performance, WIC RAW or review-export runtime tests.
Build: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags="-H=windowsgui -s -w" -o PhotoLiteFast17.exe .
Tests: go test ./...
References: https://openexr.com/en/latest/OpenEXRFileLayout.html
https://docs.acescentral.com/encodings/acescg
https://github.com/AcademySoftwareFoundation/openexr/tree/v3.5.2/src/lib/OpenEXRCore


VERSION 18.0 — FAST HDR / EXR COLOR CONTROLS
The EXR/HDR viewer adds two dedicated bars without changing the normal LDR
layout. Top: Viewer Process, exposure (-/+/preset), gamma, channels, reset and
pixel inspector (also in right-click menu). Bottom: Input Color Space, AOV
and metadata source. The bars disappear in fullscreen. Auto remains the
default input; recognized ACES container flag, chromaticities and color-space
string attributes are used. Conflicting tags are indicated. If none can be
recognized, EXR assumes ACEScg and Radiance HDR assumes Linear sRGB; manual
input selection overrides. The existing session-wide sRGB default view is
retained; select ACES sRGB or ACES Rec.709 to apply the ACES view.

ACES sRGB / ACES Rec.709 implement the ACES 1.0.3 RRT and 100-nit dim SDR
ODT reference calculations in Go, using interpolated FP32 tone/surround LUTs
for performance. Rec.709 uses the full-range BT.1886 display curve. This is
not a general OCIO engine, not ACES 2.0, and has not been compared pixel
by pixel against Nuke or validated as a reference implementation. License
embedded in the EXE and accessible through Color / exposure > ACES license.
Source: https://github.com/ampas/aces-dev/tree/v1.3/transforms/ctl

Performance: built-in EXR independent scanline blocks decoded in parallel,
ZIP buffers sized directly, unsampled preview blocks skipped; Radiance RGBE
literal runs read in batches and exponent scales precomputed. Display mapping
parallelized on CPU. Window-sized HDR preview (1920–2560 maximum edge,
subject to original size) shown first; full data loaded on demand at zoom.
No idle full-size HDR decode. Old HDR display buffers replaced after changes,
scene-linear data reused while available. Direct2D rendering unchanged.

Portable-core benchmark (Linux AMD EPYC 9V74, GOMAXPROCS=5, three iterations,
synthetic 3840x2160 HALF RGB ZIP EXR and Radiance HDR, cached local files):
                     v17       v18
EXR decode           482 ms    111 ms
Radiance HDR decode  209 ms    158 ms
sRGB display map     175 ms     40 ms
These are individual CPU stages, not measured Windows GUI opening times.
ACES reference display mapping: 321 ms full 4K (v18, same synthetic test).
47 core tests passed, including preview sample equivalence, metadata and ACES
neutral/tone curve checks; race detector passed; Windows x64 cross-build passed.
Windows runtime, exact Nuke color matching, WIC RAW and optional OpenEXRCore
DLL decoding are still unverified. The optional DLL itself is unchanged.
No new persistent files or internet access. Existing window JSON and reviews
continue working as before.
Build: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast18.exe .

VERSION 19.0 — COMPACT COLOR OVERLAY
Two compact rows above EXR/HDR: Open, Channels, AOV, pixel inspector,
reset color, Review, fullscreen, Display; graduated draggable Exposure,
Gamma and Saturation scales; zoom minus/plus, Fit, Fill, 1:1 and percentage.
Click a slider's numeric label for preset values. Drag updates are coalesced
at 55 ms intervals and processed by the existing asynchronous display mapper.
Fill covers the viewport (cropping the edges); Fit and H retain their previous
meaning; 1:1 toggles back to the prior view. Fill is exclusive to HDR layouts.
Bottom: format, resolution, compression, file size, navigation, Input color
space and Detected / Assumed / Manual / Conflict / Unknown metadata status.
Click the status for the metadata source. No playback controls. Normal LDR
layout, Review features, portability and EXR DLL integration unchanged.
Saturation is a display adjustment (0 = monochrome, 1 = original, 2 = double)
applied after the linear display transform and before output transfer encoding.
The original float pixels are preserved. Existing ACES 1.x implementation is
not a complete OCIO engine. Windows GUI/codec DLL runtime remains untested.
Build: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast19.exe .

VERSION 20.0 — CHANNEL SHORTCUTS / SEAMLESS HDR VIEW
R/G/B/A solo a channel; press the same key again or C to return to RGB.
These keys are active for HDR/EXR in normal viewing; Review drawing shortcuts and Ctrl+C remain unchanged.
Double-click any exposure/gamma/saturation scale or label to reset that parameter only.
Color control presets remain available from the context menu. Wider color dropdowns and more readable slider labels; unsupported metadata displays the fallback color space explicitly.
HDR full-resolution GPU bitmaps are preferred when they fit the 192 MiB GPU bitmap budget and hardware texture limit. Large tiled bitmaps include one-pixel filter gutters and shared aliased clip boundaries. If full-resolution GPU drawing fails, use full-resolution CPU drawing instead of silently showing a scaled preview.
RAW remains WIC or embedded JPEG preview; no LibRaw or full standalone demosaicing. Windows rendering and RAW codec behavior need real-machine validation.
Build: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast20.exe .

VERSION 21.0 — HDR TOOLBAR REFINEMENT
Exposure, Gamma and Saturation labels are centered over equal-width scales.
Scales are capped at 240 logical pixels with adaptive gaps of 20–44 pixels.
Pixel inspector and Reset color buttons are labeled, with compact Pixel / Reset
labels at narrower widths. Pixel inspector displays original linear sample values
(or preview samples when full-resolution data is unavailable). Reset color restores
all default color settings, not just exposure/gamma/saturation. No changes to
image processing, caching, color transforms, Review or keyboard shortcuts.
Build: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast21.exe .
Pixel Inspector: separate 26-logical-pixel readout above the metadata footer,
with X/Y (top-left origin), R red, G green, B blue, A white, and source/preview
indicator. Float values are sampled before display adjustments and retain
negative values and values greater than 1. Readout clears outside the image.
