# Build multi-resolution Windows icon resources from the approved PNG.
import io, struct, subprocess
from pathlib import Path
from PIL import Image
im=Image.open('icon.png').convert('RGBA')
# At 16px the double frame would merge; use an optically simplified variant.
small=Image.open('icon_small.png').convert('RGBA') if Path('icon_small.png').exists() else im
sizes=[16,24,32,48,64,128,256]
blobs=[]
for size in sizes:
    b=io.BytesIO(); (small if size == 16 else im).resize((size,size), Image.Resampling.LANCZOS).save(b,format='PNG',optimize=True)
    blobs.append(b.getvalue()); Path(f'icon{size}.png').write_bytes(blobs[-1])
header=struct.pack('<HHH',0,1,len(sizes)); group=bytearray(header); ico=bytearray(header); offset=6+16*len(sizes)
for i,(s,b) in enumerate(zip(sizes,blobs),1):
    d=s%256; entry=struct.pack('<BBBBHHI',d,d,0,0,1,32,len(b)); group+=entry+struct.pack('<H',i); ico+=entry+struct.pack('<I',offset); offset+=len(b)
Path('group.bin').write_bytes(group); Path('FotosLite.ico').write_bytes(ico+b''.join(blobs))
asm=['.section .rsrc,"dr"','root:', '.long 0,0','.short 0,0,0,3']
for kind,name in [(3,'icon'),(14,'group'),(24,'manifest')]: asm += [f'.long {kind}',f'.long ({name}_type-root)|0x80000000']
for name,ids in [('icon',list(range(1,len(sizes)+1))),('group',[1]),('manifest',[1])]:
    asm += [f'{name}_type:', '.long 0,0',f'.short 0,0,0,{len(ids)}']
    for i in ids: asm += [f'.long {i}',f'.long ({name}{i}_lang-root)|0x80000000']
    for i in ids:
        k=f'{name}{i}'; asm += [f'{k}_lang:', '.long 0,0','.short 0,0,0,1','.long 1033',f'.long {k}_entry-root']
    for i in ids:
        k=f'{name}{i}'; asm += [f'{k}_entry:',f'.long root@IMGREL + ({k}_data-root)',f'.long {k}_end-{k}_data','.long 0,0']
for k,path in [(f'icon{i}',f'icon{s}.png') for i,s in enumerate(sizes,1)]+[('group1','group.bin'),('manifest1','app.manifest')]:
    asm += ['.p2align 2',f'{k}_data:',f'.incbin "{path}"',f'{k}_end:']
Path('resource.asm').write_text('\n'.join(asm)+'\n')
subprocess.run(['clang','--target=x86_64-w64-windows-gnu','-c','resource.asm','-o','resource.syso'],check=True)
