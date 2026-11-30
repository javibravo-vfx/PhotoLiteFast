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
