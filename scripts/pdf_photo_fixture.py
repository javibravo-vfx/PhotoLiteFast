"""Build a temporary three-page PDF containing large RGB images."""
import sys
from PIL import Image
import numpy as np

w,h=5000,3500
x=np.arange(w,dtype=np.uint16)[None,:]
y=np.arange(h,dtype=np.uint16)[:,None]
pages=[]
for n in range(3):
    rgb=np.stack(((x+y*2+n*40)%256,(x*2+y+n*80)%256,(x*3+y*3+n*120)%256),axis=-1).astype(np.uint8)
    pages.append(Image.fromarray(rgb))
pages[0].save(sys.argv[1],format="PDF",save_all=True,append_images=pages[1:],quality=92)
