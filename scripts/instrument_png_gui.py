from pathlib import Path
p=Path("main.go")
s=p.read_text(encoding="utf-8")
a="if q.panorama { lim = 4096 }"
assert s.count(a)==1
p.write_text(s.replace(a,a+'\n\tif strings.EqualFold(filepath.Ext(q.path), ".png") && os.Getenv("PHOTO_LITE_PNG_DIRECT_TEST")=="1" && !q.full {lim=8192}'),encoding="utf-8")
