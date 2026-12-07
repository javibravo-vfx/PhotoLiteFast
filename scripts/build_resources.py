"""Build the existing icon, manifest and version resource for Windows x64."""
import re
import shutil
import struct
import subprocess
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def parse_version(version):
    """SemVer core and optional prerelease; Windows uses a four-part number."""
    n = r'(0|[1-9][0-9]*)'
    match = re.fullmatch(n + r'\.' + n + r'\.' + n + r'(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?', version)
    if not match:
        raise ValueError('VERSION must be major.minor.patch, optionally with a prerelease suffix')
    prerelease = match.group(4)
    if prerelease and any(p.isdigit() and len(p) > 1 and p.startswith('0') for p in prerelease.split('.')):
        raise ValueError('Numeric prerelease identifiers cannot have leading zeros')
    parts = tuple(map(int, match.group(1, 2, 3))) + (0,)
    if max(parts) > 65535:
        raise ValueError('Windows version components must fit in 16 bits')
    return version, parts


def read_version():
    return parse_version((ROOT / 'app' / 'VERSION').read_text(encoding='ascii').strip())


def utf16(value):
    return (value + '\0').encode('utf-16le')


def aligned(value):
    return value + b'\0' * (-len(value) % 4)


def block(key, value=b'', kind=0, children=()):
    length = len(value) // 2 if kind == 1 else len(value)
    data = aligned(struct.pack('<HHH', 0, length, kind) + utf16(key)) + value
    for child in children:
        data = aligned(data) + child
    return struct.pack('<H', len(data)) + data[2:]


def version_info(version, parts):
    major, minor, build, revision = parts
    ms, ls = (major << 16) | minor, (build << 16) | revision
    fixed = struct.pack('<13I', 0xFEEF04BD, 0x10000, ms, ls, ms, ls,
                        0x3F, 2 if '-' in version else 0, 0x40004, 1, 0, 0, 0)
    fields = {
        'CompanyName': 'Javi Bravo',
        'FileDescription': 'Photo Lite Fast',
        'FileVersion': '.'.join(map(str, parts)),
        'InternalName': 'PhotoLiteFast',
        'OriginalFilename': 'PhotoLiteFast.exe',
        'ProductName': 'Photo Lite Fast',
        'ProductVersion': version,
    }
    strings = block('StringFileInfo', kind=1, children=[
        block('040904B0', kind=1, children=[
            block(key, utf16(value), kind=1) for key, value in fields.items()
        ])
    ])
    translation = block('VarFileInfo', kind=1, children=[
        block('Translation', struct.pack('<HH', 0x0409, 1200))
    ])
    return block('VS_VERSION_INFO', fixed, children=[strings, translation])


def main():
    version, parts = read_version()
    with tempfile.TemporaryDirectory() as tmp:
        temp = Path(tmp)
        for name in ('resource.asm', 'group.bin'):
            shutil.copyfile(ROOT / 'resources' / name, temp / name)
        for size in (16, 24, 32, 48, 64, 128, 256):
            name = f'icon{size}.png'
            shutil.copyfile(ROOT / 'assets' / name, temp / name)
        template = (ROOT / 'resources' / 'app.manifest.in').read_text(encoding='utf-8')
        if template.count('@VERSION@') != 1:
            raise ValueError('Manifest must contain one version placeholder')
        (temp / 'app.manifest').write_text(template.replace('@VERSION@', '.'.join(map(str, parts))), encoding='utf-8')
        (temp / 'version_info.bin').write_bytes(version_info(version, parts))
        subprocess.run(['clang', '--target=x86_64-w64-windows-gnu', '-c', 'resource.asm', '-o', 'resource.syso'], cwd=temp, check=True)
        shutil.copyfile(temp / 'resource.syso', ROOT / 'app' / 'resource_windows_amd64.syso')
    print(f'Generated Windows resources for {version}')


if __name__ == '__main__':
    main()
