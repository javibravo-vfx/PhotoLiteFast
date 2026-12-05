from pathlib import Path
import numpy as np
from PIL import Image
out=Path("tests/png-fixtures")
out.mkdir(parents=True,exist_ok=True)
rng=np.random.default_rng(412)
# Synthetic gradients plus reproducible grain and alpha edges. No external assets.
for w,h,mode,grain in [(3840,2160,"RGB",False),(3840,2160,"RGBA",True),(6144,3456,"RGBA",False),(7680,4320,"RGB",True),(7680,4320,"RGBA",False)]:
    x=np.arange(w,dtype=np.uint16)[None,:]
    y=np.arange(h,dtype=np.uint16)[:,None]
    a=np.empty((h,w,len(mode)),dtype=np.uint8)
    for c in range(3):
        a[:,:,c]=((x//(c+3)+y//(c+5)+c*47)%256).astype(np.uint8)
        if grain:
            a[:,:,c]+=rng.integers(0,32,size=(h,w),dtype=np.uint8)
    if mode=="RGBA":
        a[:,:,3]=np.where((x//128+y//128)%4==0,((x+y)%256),255).astype(np.uint8)
    path=out/f"{w}x{h}_{mode}_{'grain' if grain else 'smooth'}.png"
    Image.fromarray(a).save(path,compress_level=6)
    print(path,path.stat().st_size,flush=True)
    del a,x,y
# Additional 16-bit grayscale to detect unsafe fast-path assumptions.
w,h=4096,2160
a=((np.arange(w,dtype=np.uint32)[None,:]*19+np.arange(h,dtype=np.uint32)[:,None]*11)%65536).astype(np.uint16)
path=out/"4096x2160_gray16.png"
Image.fromarray(a).save(path,compress_level=6)
print(path,path.stat().st_size,flush=True)
