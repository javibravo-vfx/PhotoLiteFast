# Photo Lite Fast 25.0 — Portable

**by Javi Bravo** — visor de imágenes portable para Windows 10/11 x64 con herramientas de review para VFX.

## Descargas — Windows 10/11 x64

**[Portable Extended (recomendada para VFX)](https://github.com/javibravo-vfx/PhotoLiteFast/releases/download/v25.0/PhotoLiteFast25_Extended.zip):** ZIP con el EXE y las bibliotecas OpenEXRCore. Descomprimir todo en una carpeta y ejecutar el EXE. No requiere instalación. No separar el EXE de las DLL. Incluye soporte experimental para EXR PIZ, PXR24, B44/B44A, DWAA/DWAB y otros formatos compatibles con el backend.

**[Portable Standalone](https://github.com/javibravo-vfx/PhotoLiteFast/releases/download/v25.0/PhotoLiteFast25.exe):** EXE único, sin DLL adicionales. Abre imágenes comunes, HDR y EXR sin compresión, RLE, ZIPS y ZIP. No incluye el backend EXR extendido.

[Ver descargas de la última release](https://github.com/javibravo-vfx/PhotoLiteFast/releases/latest)

Ambas variantes usan el mismo visor. Los RAW dependen de los códecs de Windows o de la preview embebida; no se garantiza el revelado completo de cámara. El estado de ventana se guarda junto al EXE; no hay instalador ni caché persistente de imágenes.

- Navegación rápida por carpetas, caché en RAM, zoom y pan con Direct2D y WIC.
- JPEG, PNG, TIFF y otros formatos compatibles con WIC; EXR y Radiance HDR con controles de color, canales y AOVs. Extended añade DLLs de OpenEXRCore para compresiones adicionales (experimentales). RAW de cámara mediante WIC o preview embebida; no revelado completo LibRaw.
- Review vectorial: pincel, flechas curvas, texto editable, marcadores numerados, goma, selección múltiple y exportaciones PNG/JPG/JPG 4K. Las notas editables se guardan en `imagen.ext.review.json` al guardar; no se modifica la imagen original.
- Portable, sin instalación ni caché persistente de imágenes. Recuerda la ventana en un pequeño JSON junto al ejecutable.
- Integración con [VFX Explorer](https://github.com/javibravo-vfx/VFX-Explorer): coloca `PhotoLiteFast*.exe` junto al explorador.
- V25: About en el menú contextual con crédito y enlace a este repositorio.

Consulta [README.txt](README.txt) para atajos, changelog y limitaciones. La gestión de color ACES 1.x no sustituye una configuración OCIO completa. La validación visual y el rendimiento en Windows siguen pendientes.

## Compilar

```sh
go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast25.exe .
```

GitHub Actions compila el EXE, construye OpenEXRCore 3.5.2 desde el código oficial, verifica los decodificadores en Windows y publica el ZIP Extended portable junto con el EXE. El ZIP incluye las licencias de las dependencias.
