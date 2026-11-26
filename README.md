# Photo Lite Fast

Visor de imágenes nativo y portable para Windows 10/11 x64, con modo **Review** para anotar frames
(rectángulos, flechas, texto, notas numeradas, trazo libre) y exportar. Sin instalación, sin runtime externo.

- WIC para decodificar, Direct2D/DirectWrite para dibujar.
- Las notas se guardan al lado de la imagen como `imagen.ext.review.json` (la original nunca se modifica).
- Funciona como visor de [VFX Explorer](https://github.com/javibravo-vfx/VFX-Explorer): si `PhotoLiteFast*.exe`
  está en la carpeta de VFX Explorer, lo usa automáticamente para abrir imágenes.

El detalle de atajos, herramientas y cambios por versión está en [README.txt](README.txt).

## Compilar

```
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast14.exe .
go test ./...
```

GitHub Actions lo compila en cada push (artefacto `PhotoLiteFast-win64`) y, con un tag `v*`, lo publica como Release.

Creado por Javi Bravo · [github.com/javibravo-vfx](https://github.com/javibravo-vfx)
