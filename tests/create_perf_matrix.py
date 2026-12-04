# Deterministic synthetic fixtures; generated only for the performance PR.
from pathlib import Path
import gc
import numpy as np
import OpenEXR

out = Path("tests/perf-matrix")
out.mkdir(parents=True, exist_ok=True)

def channels(w, h, aovs):
    x = np.arange(w, dtype=np.float32)[None, :]
    y = np.arange(h, dtype=np.float32)[:, None]
    result = {}
    for i in range(aovs - 1):
        prefix = "" if i == 0 else f"aov{i:02d}."
        for j, c in enumerate("RGB"):
            v = (x * (j + 1) + y * (i + 2) + i * 31) % 509
            result[prefix + c] = (v / 256 + i * .03125).astype(np.float16)
    result["A"] = ((x + y) % 257 / 256).astype(np.float16)
    result["depth.Z"] = (x + y * .25).astype(np.float32)
    return result

def write(w, h, n, codecs):
    ch = channels(w, h, n)
    for codec in codecs:
        compression = OpenEXR.NO_COMPRESSION if codec == "NONE" else getattr(OpenEXR, codec + "_COMPRESSION")
        path = out / f"{codec}_{w}x{h}_{n}.exr"
        with OpenEXR.File({"compression": compression, "type": OpenEXR.scanlineimage}, ch) as f:
            f.write(str(path))
        print(path.name, path.stat().st_size, flush=True)
    del ch
    gc.collect()

write(2048, 1080, 3, ("NONE", "RLE", "ZIPS", "ZIP", "PIZ", "DWAA", "DWAB", "PXR24", "B44", "B44A"))
write(4096, 2160, 12, ("ZIP",))
write(2048, 1080, 30, ("ZIP",))
write(1281, 721, 36, ("ZIP",))
write(5120, 2880, 3, ("ZIP",))
