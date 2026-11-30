package main

// Only the part that replaces the native caption is added to client
// geometry. The tool strip itself is unchanged from v26.
func withWindowCaption(v viewerLayout, h int) viewerLayout {
	if h <= 0 { return v }
	v.topH += h
	l := &v.hdrLayout
	for _, b := range []*hdrBox{&l.open,&l.channel,&l.layer,&l.review,&l.inspect,&l.reset,&l.full,&l.display,&l.sliders[0],&l.sliders[1],&l.sliders[2]} {
		if b.h > 0 { b.y += h }
	}
	return v
}

// All coordinates here are physical pixels. Use symmetric margins to
// center on the window, even when the caption controls occupy one side.
func centeredCaptionBox(w,h,left,right int) hdrBox {
	margin:=max(left,right)
	return hdrBox{margin,0,max(0,w-2*margin),h}
}
