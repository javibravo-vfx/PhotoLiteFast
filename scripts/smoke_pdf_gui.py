"""Exercise the actual packaged viewer, not only the renderer unit tests."""
import argparse
from pathlib import Path
import shutil
import tempfile
from PIL import Image, ImageDraw
from benchmark_startup_windows import run

def main():
    p=argparse.ArgumentParser()
    p.add_argument("--exe",type=Path,required=True)
    exe=p.parse_args().exe.resolve()
    with tempfile.TemporaryDirectory(prefix="plf-pdf-gui-") as t:
        root=Path(t)
        app=root/"portable"
        shutil.copytree(exe.parent,app)
        pdf=root/"PDF prueba – página.pdf"
        im=Image.new("RGB",(4000,6400),"white")
        d=ImageDraw.Draw(im)
        d.rectangle((40,40,3960,6360),outline="blue",width=12)
        d.text((100,100),"Photo Lite Fast PDF GUI",fill="black")
        im.save(pdf,format="PDF",save_all=True,append_images=[Image.new("RGB",(1600,1000),"navy")])
        # This requires an actual painted page from the normal GUI executable.
        result=run(app/exe.name,pdf,root/"trace.json","pdf-gui",0,"pdf")
        print("PDF GUI smoke passed:",result["scenario"])

if __name__=="__main__":
    main()
