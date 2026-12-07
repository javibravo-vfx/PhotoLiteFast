<div align="center">
  <img src="assets/icon256.png" width="96" alt="Photo Lite Fast logo">
  <h1>Photo Lite Fast</h1>
  <p><strong>A fast, native image viewer with VFX review tools for Windows.</strong></p>
  <p>Browse. Inspect. Annotate. Share.</p>
  <a href="https://github.com/javibravo-vfx/PhotoLiteFast/releases/download/v0.42.0/PhotoLiteFast_0.42.0_Windows_x64_Portable.zip"><img src="https://img.shields.io/github/v/release/javibravo-vfx/PhotoLiteFast?style=flat-square&color=00a9c7&label=Download" alt="Download latest release"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%2F%2011%20x64-0078D4?style=flat-square" alt="Windows 10/11 x64">
  <img src="https://img.shields.io/badge/Portable-No%20installation-555555?style=flat-square" alt="Portable">
  <a href="https://github.com/javibravo-vfx/PhotoLiteFast/actions/workflows/build.yml"><img src="https://github.com/javibravo-vfx/PhotoLiteFast/actions/workflows/build.yml/badge.svg" alt="Build Windows"></a>
  <p><strong><a href="https://github.com/javibravo-vfx/PhotoLiteFast/releases/download/v0.42.0/PhotoLiteFast_0.42.0_Windows_x64_Portable.zip">Download ZIP for Windows</a></strong> · <a href="#review-mode">Review Mode</a> · <a href="#hdr--exr">HDR &amp; EXR</a> · <a href="#keyboard-shortcuts">Shortcuts</a></p>
</div>

---

Photo Lite Fast is a lightweight, portable viewer built for everyday image browsing and visual effects workflows. It combines native Windows rendering, floating-point image inspection and editable on-image annotations in a compact application.

## Download

| Platform | Direct download |
| :--- | :--- |
| **Windows 10 / 11 (64-bit)** | **[Photo Lite Fast — Portable ZIP](https://github.com/javibravo-vfx/PhotoLiteFast/releases/download/v0.42.0/PhotoLiteFast_0.42.0_Windows_x64_Portable.zip)** |

1. Click the ZIP link above to download the latest stable version.
2. Extract the ZIP. It contains a single `PhotoLiteFast` folder.
3. Run `PhotoLiteFast/PhotoLiteFast.exe`.

No installer required. Keep the OpenEXR DLLs alongside the executable. To update, merge the new `PhotoLiteFast` folder with your existing application folder. The executable filename stays the same across versions.

[Release notes and previous versions](https://github.com/javibravo-vfx/PhotoLiteFast/releases/latest).

**Versioning:** Starting with 0.36.0, Photo Lite Fast uses [Semantic Versioning](https://semver.org/). It succeeds the legacy 35.0 development release; previous tags remain in the release history.

<!-- screenshot-gallery:start -->

![Photo Lite Fast — native image viewer](docs/screenshots/viewer.jpg)

<details open>
<summary><strong>Review Mode — editable annotations</strong></summary>

![Photo Lite Fast — Review Mode with curved arrows, numbered notes and text](docs/screenshots/review-mode.jpg)

</details>

<details open>
<summary><strong>HDR &amp; EXR — floating-point image controls</strong></summary>

![Photo Lite Fast — EXR viewer with exposure and color controls](docs/screenshots/hdr-exr.jpg)

</details>

<sub>Actual Windows application screenshots using an original procedural demo scene.</sub>

<!-- screenshot-gallery:end -->

## Image viewer

- Fast folder navigation with cached previews, WIC decoding and native Direct2D/DirectWrite rendering.
- Mouse-centered zoom, smooth pan, Fit, Fill, 1:1 and fullscreen.
- RGB, R, G, B and Alpha channel inspection, image metadata and pixel readout.
- Open images with drag & drop, Ctrl+O, or by passing a file path from an external file manager.
- Remembers window placement and monitor in a small portable JSON file next to the executable.
- Delete sends local files to the Recycle Bin immediately. NAS, mapped network drives and UNC paths require explicit confirmation before permanent deletion.

## HDR & EXR

Designed for inspecting linear images without leaving the viewer.

| Feature | Details |
| :--- | :--- |
| **OpenEXR & Radiance HDR** | Floating-point images, AOV/layer selection and pixel inspection |
| **Color management** | ACES Rec.709 and sRGB display transforms; ACEScg, ACES2065-1, Linear sRGB and ADX10 (Cineon log) inputs |
| **Exposure, gamma, saturation** | Interactive controls for HDR/EXR and DPX/Cineon |
| **Automatic color detection** | Format-aware defaults, chromaticities and recognized metadata; manual overrides |
| **Extended EXR decoding** | Bundled OpenEXRCore 3.5.2, including experimental support for PIZ, DWAA, DWAB, PXR24, B44 and B44A |

The built-in ACES 1.x transforms are not a full OCIO configuration or a replacement for a color-managed compositing application.

## Review Mode

Press **M** or click **Review** to turn any open frame into an editable review canvas.

- Draw freehand or stabilized smooth strokes, lines, rectangles, ellipses and three-point curved arrows — lines, arrows and smooth strokes also come in dashed versions.
- Add editable text and numbered markers; customize colors, stroke width, font, marker style and arrowheads.
- Select, move, resize and edit annotations individually or as a group, with undo and redo.
- Save notes beside each image as `image.ext.review.json`. Reopen them later or toggle their visibility with Shift+M.
- Copy an annotated frame or export PNG, JPG or JPG limited to 3840 × 2160. The original image is never modified.

Great for comp notes, paint fixes, cleanup, tracking feedback and frame-by-frame review. Annotation exports are 8-bit review images, not floating-point VFX interchange files.

## Supported formats

| Format | Support |
| :--- | :--- |
| JPEG, PNG, TIFF, BMP and other WIC formats | Standard image viewing; additional formats depend on Windows codecs |
| EXR, HDR | Floating-point viewing, color controls and channels/AOVs where supported |
| DPX, Cineon | 8/10/12/16-bit; log scans shown through the ACES ADX10 input transform, with the same color controls |
| TGA | Built-in reader: uncompressed and RLE, true-color, color-mapped and grayscale, with alpha |
| PSD, PSB | Flattened composite (RGB/grayscale, 8/16-bit); requires "Maximize compatibility" |
| DDS | Through the Windows WIC codec |
| Camera RAW, including DNG | WIC decoding or embedded previews; not a full RAW development engine |
| Animated / multi-page files | First frame or page |

## Keyboard shortcuts

| Viewer | Review Mode |
| :--- | :--- |
| **Ctrl+O** — Open image | **M** — Enter/exit Review |
| **← / →** — Previous/next image | **V** — Selection |
| **Home / End** — First/last image | **B / S** — Freehand / smooth brush (Shift+S dashed) |
| **Mouse wheel** — Zoom at cursor | **A / L** — Arrow / line (Shift: dashed) |
| **F / H** — Fit / no upscaling | **R / O** — Rectangle / ellipse |
| **1** — Toggle 1:1 | **T / N** — Text / numbered marker |
| **F11** — Fullscreen | **X** — Eraser |
| **Esc** — Close application | **Esc** — Close application (save safeguards) |
| **R / G / B / A** — Solo channel | **Ctrl+Z / Ctrl+Y** — Undo / redo |
| **C** — RGB | **Ctrl+S** — Save editable review |
| **Ctrl+C** — Copy clean image | **Ctrl+E** — Export review |
| **Delete** — Delete image (confirm on network) | **Delete** — Remove selected annotation |

See [the complete manual and changelog](docs/README.txt) for all controls, format limitations and version history.

## Built for VFX workflows

Use Photo Lite Fast as a companion to [VFX Explorer](https://github.com/javibravo-vfx/VFX-Explorer) or launch it from XYplorer and other file managers. The executable accepts an image path as an argument.

Native Windows application written in Go. No Electron, bundled browser or installer. The portable package includes OpenEXRCore and the applicable third-party licenses.

<details>
<summary><strong>Build from source</strong></summary>

Requires Go 1.23+, Python 3 and Clang with Windows x64 target support.

Repository layout: `app/` contains the Go application and its unit tests (including the embedded ACES license); `assets/` contains the icons; `resources/` contains Windows resource inputs; `docs/` contains the manual, changelog and screenshots; `scripts/` contains build and maintenance tools; and `tests/` contains test fixtures and fixture generators. Run the commands below from the repository root.

```sh
go test ./...
python scripts/build_resources.py
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast.exe ./app
```

`app/VERSION` is the source of the application version (MAJOR.MINOR.PATCH, optionally with a prerelease suffix). [GitHub Actions](.github/workflows/build.yml) builds the Windows executable and OpenEXRCore from its pinned official source, validates decoding and packages the portable release.

</details>

---

<div align="center">
  <strong>Photo Lite Fast</strong> · by Javi Bravo<br>
  <a href="https://github.com/javibravo-vfx/PhotoLiteFast/releases">Releases &amp; changelog</a> · <a href="https://github.com/javibravo-vfx/PhotoLiteFast/issues">Issues</a> · <a href="https://github.com/javibravo-vfx/VFX-Explorer">VFX Explorer</a>
</div>
