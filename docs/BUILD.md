# Build from source

Requires Go 1.23+, Python 3 and Clang with Windows x64 target support.

Repository layout: `app/` contains the Go application and its unit tests (including the embedded ACES license); `assets/` contains the icons; `resources/` contains Windows resource inputs; `docs/` contains the manual, changelog and screenshots; `scripts/` contains build and maintenance tools; and `tests/` contains test fixtures and fixture generators. Run the commands below from the repository root.

```sh
go test ./...
python scripts/build_resources.py
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H windowsgui" -o PhotoLiteFast.exe ./app
```

`app/VERSION` is the source of the application version (MAJOR.MINOR.PATCH, optionally with a prerelease suffix). [GitHub Actions](../.github/workflows/build.yml) builds the Windows executable and OpenEXRCore from its pinned official source, validates decoding and packages the portable release.
