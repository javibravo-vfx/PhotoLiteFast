"""Regenerate the approved vector icon and Windows icon group.

Requires Inkscape (CLI) for authoring only; existing build_resources.py
compiles the committed PNGs into Windows resources without Inkscape.
"""
import shutil
import struct
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / 'assets'
SIZES = (16, 24, 32, 48, 64, 128, 256)


def render(inkscape, size, destination):
    subprocess.run([
        inkscape, str(ASSETS / 'icon.svg'), '--export-area-page',
        f'--export-width={size}', f'--export-height={size}',
        '--export-background-opacity=0', f'--export-filename={destination}',
    ], check=True)
    data = destination.read_bytes()
    if data[:8] != b'\x89PNG\r\n\x1a\n' or struct.unpack_from('>II', data, 16) != (size, size):
        raise ValueError(f'Unexpected PNG dimensions: {destination}')
    if data[25] != 6:
        raise ValueError(f'Expected RGBA PNG: {destination}')
    return data


def main():
    inkscape = shutil.which('inkscape')
    if not inkscape:
        raise SystemExit('Inkscape CLI is required to regenerate icons; use scripts/build_resources.py for normal builds.')
    render(inkscape, 1024, ASSETS / 'icon.png')
    # Keep the historical small source/preview synchronized. The new single
    # frame is suitable for all sizes; no separate design is needed at 16px.
    shutil.copyfile(ASSETS / 'icon.svg', ASSETS / 'icon_small.svg')
    render(inkscape, 512, ASSETS / 'icon_small.png')

    blobs = [render(inkscape, size, ASSETS / f'icon{size}.png') for size in SIZES]
    header = struct.pack('<HHH', 0, 1, len(SIZES))
    group = bytearray(header)
    ico = bytearray(header)
    offset = 6 + 16 * len(SIZES)
    for i, (size, data) in enumerate(zip(SIZES, blobs), 1):
        dimension = size % 256
        entry = struct.pack('<BBBBHHI', dimension, dimension, 0, 0, 1, 32, len(data))
        group += entry + struct.pack('<H', i)
        ico += entry + struct.pack('<I', offset)
        offset += len(data)

    (ROOT / 'resources' / 'group.bin').write_bytes(group)
    (ASSETS / 'FotosLite.ico').write_bytes(ico + b''.join(blobs))
    # Preserve the manifest/version resource assembly; build_resources.py
    # regenerates the .syso separately using the current app/VERSION.


if __name__ == '__main__':
    main()
