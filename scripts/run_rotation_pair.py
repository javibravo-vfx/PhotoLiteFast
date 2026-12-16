from benchmark_startup_windows import run
import numpy as np, hashlib, zipfile, io, urllib.request, statistics as st
from PIL import Image
from pathlib import Path
apps={}
data=urllib.request.urlopen("https://github.com/javibravo-vfx/PhotoLiteFast/releases/download/v0.42.4/PhotoLiteFast_0.42.4_Windows_x64_Portable.zip",timeout=30).read()
assert hashlib.sha256(data).hexdigest()=="bdc8c98f12aba4432b4f97b106305a57d6093927063217a311d07c389495a6e7"
zipfile.ZipFile(io.BytesIO(data)).extractall("v4")
apps[4]=next(Path("v4").resolve().rglob("PhotoLiteFast.exe"))
data=urllib.request.urlopen("https://github.com/javibravo-vfx/PhotoLiteFast/releases/download/v0.42.5/PhotoLiteFast_0.42.5_Windows_x64_Portable.zip",timeout=30).read()
assert hashlib.sha256(data).hexdigest()=="15cdceb5a17fd5cd8933b1e65755acebb0dacdc5a9b81dde55fefbbaa46ab41b"
zipfile.ZipFile(io.BytesIO(data)).extractall("v5")
apps[5]=next(Path("v5").resolve().rglob("PhotoLiteFast.exe"))
a=np.random.default_rng(36).integers(0,32,(4080,3060,3),dtype=np.uint8)
a+=np.arange(3060,dtype=np.uint8)[None,:,None]
im=Image.fromarray(a)
for case in ["empty","jpg","png","exif8"]:
 p=None
 if case!="empty":
  root=Path(case).resolve();root.mkdir()
  p=root/("sample.png" if case=="png" else "sample.jpg")
  if case=="exif8":
   ex=Image.Exif();ex[274]=8;im.save(p,quality=90,exif=ex)
  else:im.save(p,quality=90)
 for v in apps: print("app",v,apps[v])
 results={4:[],5:[]};failed=set()
 for i in range(-1,8):
  for v in ([4,5] if i%2==0 else [5,4]):
   if v in failed:continue
   try:
    r=run(apps[v],p,Path(f"{case}-{i}-{v}.json").resolve(),str(v),i,case)
   except RuntimeError as e:
    print("FAILCASE",case,v,str(e));failed.add(v);continue
   events={e["name"]:e["from_process_ms"] for e in r["events"]}
   if i>=0:results[v].append((events["first_image_drawn" if p else "initial_window_painted"],r["peak_working_set_bytes"]/1048576))
 for v,rows in results.items():
  if rows: print("MEASURE",case,v,len(rows),[round(st.median(col),2) for col in zip(*rows)],"ms MiB",flush=True)
