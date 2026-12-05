from pathlib import Path
import numpy as np
import OpenEXR

out = Path("tests/extended-fixtures")
out.mkdir(parents=True, exist_ok=True)
shape = (64, 96)
channels = {k: np.full(shape, v, dtype=np.float16) for k, v in zip("RGB", (0.5, 0.25, 0.125))}
for codec in ("PIZ", "DWAA", "DWAB", "PXR24", "B44", "B44A"):
    with OpenEXR.File({"compression": getattr(OpenEXR, codec + "_COMPRESSION")}, channels) as f:
        f.write(str(out / (codec + ".exr")))

# Exercise the real DLL path with contradictory stored color tags plus
# FilmLight pipeline metadata. ZIP supplies the native-decoder equivalent.
for codec in ("PIZ", "ZIP"):
    header = {
        "compression": getattr(OpenEXR, codec + "_COMPRESSION"),
        "colorInteropID": "lin_ap1_scene",
        "ocio:colorspace": "ACES2065-1",
        "uk.ltd.filmlight.InputColourSpace": "Sony: Linear / S-Gamut3 / Venice",
        "uk.ltd.filmlight.ViewingColourSpace": "ACES: Linear / AP0",
        "uk.ltd.filmlight.WorkingColourSpace": "ACEScct: ACEScct / AP1",
    }
    with OpenEXR.File(header, channels) as f:
        f.write(str(out / ("metadata_" + codec + ".exr")))


# Non-constant channels, odd dimensions and multiple chunks to expose
# stale buffers, edge rows, incorrect channel mapping and worker overlap.
h, w = 721, 1281
y, x = np.indices((h, w), dtype=np.float32)
multi = {}
for i, layer in enumerate(("", "diffuse.", "specular.", "reflection.")):
    for j, channel in enumerate("RGB"):
        multi[layer + channel] = (((x * (j + 1) + y * (i + 2)) % 257) / 128 + i * .1).astype(np.float16)
multi["depth.Z"] = (x + y * .25).astype(np.float32)
for codec in ("PIZ", "DWAA", "DWAB", "ZIP"):
    header = {"compression": getattr(OpenEXR, codec + "_COMPRESSION")}
    with OpenEXR.File(header, multi) as f:
        f.write(str(out / ("multi_" + codec + ".exr")))
# Tiled level-zero image with partial right and bottom tiles.
tile = OpenEXR.TileDescription()
tile.xSize, tile.ySize = 64, 64
tile.mode = OpenEXR.ONE_LEVEL
tile.roundingMode = OpenEXR.ROUND_DOWN
with OpenEXR.File({"compression": OpenEXR.PIZ_COMPRESSION, "type": OpenEXR.tiledimage, "tiles": tile}, multi) as f:
    f.write(str(out / "multi_tiled.exr"))

# Multipart fixture: two different windows, one scanline part and one tiled.
# Same display window and pixel aspect ratio across parts, as required.
display = (np.array([0, 0], dtype=np.int32), np.array([w-1, h-1], dtype=np.int32))
def shifted(dx, dy):
    return (np.array([dx, dy], dtype=np.int32), np.array([w-1+dx, h-1+dy], dtype=np.int32))
alpha = ((x + y) % 257 / 256).astype(np.float16)
part0 = OpenEXR.Part({"compression": OpenEXR.PIZ_COMPRESSION, "type": OpenEXR.scanlineimage, "dataWindow": shifted(-8,-4), "displayWindow": display}, {**multi, "A": alpha})
part1 = OpenEXR.Part({"compression": OpenEXR.ZIP_COMPRESSION, "type": OpenEXR.tiledimage, "tiles": tile, "dataWindow": shifted(3,2), "displayWindow": display}, {**multi, "A": alpha})
with OpenEXR.File([part0, part1]) as f:
    f.write(str(out / "multi_multipart.exr"))
