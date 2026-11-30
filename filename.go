package main

import "path/filepath"

// Middle truncation keeps both the start of a shot name and its suffix
// (including the frame number and extension). Width is measured by caller,
// not guessed from byte length; Unicode code points are never split.
func fitViewerFilename(name string, width int, measure func(string) int) string {
	if name == "" || width <= 0 { return "" }
	if measure(name) <= width { return name }
	const ellipsis = "…"
	ext := filepath.Ext(name)
	stem := []rune(name[:len(name)-len(ext)])
	if measure(ellipsis+ext) > width {
		if measure(ellipsis) <= width { return ellipsis }
		return ""
	}
	// Keep up to half of the available stem at the end, so frame numbers
	// survive ordinary truncation while the start still identifies the shot.
	makeName := func(n int) string {
		tail := n/2
		head := n-tail
		return string(stem[:head])+ellipsis+string(stem[len(stem)-tail:])+ext
	}
	lo,hi:=0,len(stem)-1
	if hi < 0 { return ellipsis+ext }
	for lo<hi {
		mid := lo+(hi-lo+1)/2
		if measure(makeName(mid))<=width { lo=mid } else { hi=mid-1 }
	}
	return makeName(lo)
}
