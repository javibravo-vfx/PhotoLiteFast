# Photo Lite Fast — Portable

**by Javi Bravo** — visor de imágenes portable para Windows 10/11 x64 con herramientas de review para VFX.

## Descargar — Windows 10/11 x64

**[Download latest release — Portable ZIP](https://github.com/javibravo-vfx/PhotoLiteFast/releases/latest)**

Descomprimí el ZIP completo en una carpeta y ejecutá `PhotoLiteFast.exe`. No requiere instalación. Todas las DLL necesarias para el soporte EXR extendido y sus licencias están incluidas.

[Última versión y código fuente](https://github.com/javibravo-vfx/PhotoLiteFast/releases/latest)

- Navegación rápida por carpetas, caché en RAM, zoom y pan con Direct2D y WIC.
- JPEG, PNG, TIFF y otros formatos compatibles con WIC; EXR y Radiance HDR con controles de color, canales y AOVs. Incluye OpenEXRCore para compresiones adicionales (experimentales), como PIZ, DWAA, DWAB, PXR24 y B44/B44A. RAW de cámara mediante WIC o preview embebida; no revelado completo LibRaw.
- Review vectorial: pincel, flechas curvas, texto editable, marcadores numerados, goma, selección múltiple y exportaciones PNG/JPG/JPG 4K. Las notas editables se guardan en `imagen.ext.review.json` al guardar; no se modifica la imagen original.
- Portable, sin instalación ni caché persistente de imágenes. Recuerda la ventana en un pequeño JSON junto al ejecutable.
- Integración con [VFX Explorer](https://github.com/javibravo-vfx/VFX-Explorer): coloca el EXE y sus DLL junto al explorador.
- V35: stable executable filename and synchronized Windows file/product version metadata.
- V34: centered filename and extension in the native title bar; fixed application name on the left and no title flicker or polling.
- V33: improve native title centering with non-whitespace blank padding and geometry/font fallbacks.
- V32: aproximación de centrado del nombre en el título nativo sin modificar el marco de Windows.
- V31: restaura la barra de título nativa y el comportamiento de foco de v25/v26. Conserva las mejoras de color de v26.
- V26: automatic format-aware color display (EXR: ACES Rec.709; HDR: sRGB), deterministic pixel color metadata and separate EXR/HDR manual overrides.
- V25: About en el menú contextual con crédito y enlace a este repositorio.

Consulta [README.txt](README.txt) para atajos, changelog y limitaciones. La gestión de color ACES 1.x no sustituye una configuración OCIO completa. La validación visual y el rendimiento en Windows siguen pendientes.

## Compilar

```sh
go test ./...
python scripts/build_resources.py
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast.exe .
```

`VERSION` es la fuente de versión. La generación de recursos requiere Python 3 y Clang con soporte de Windows x64. Ejecutá el generador antes de compilar el EXE. GitHub Actions compila el EXE, construye OpenEXRCore 3.5.2 desde el código oficial, verifica los decodificadores en Windows y publica únicamente el ZIP portable completo. El ZIP incluye las licencias de las dependencias.
