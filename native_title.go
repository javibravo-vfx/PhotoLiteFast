package main

import "strings"

// U+2800 is a blank Braille pattern, not Unicode whitespace.
// Native caption renderers may discard ordinary leading spaces.
const nativeTitleBlank = "\u2800"

func nativeTitlePadding(name string, center,left,right,nameWidth,blankWidth int) string {
	if blankWidth <= 0 || nameWidth <= 0 || right <= left { return name }
	target := center-nameWidth/2
	if limit := right-nameWidth; target > limit { target = limit }
	if target <= left { return name }
	count := (target-left)/blankWidth
	if count > 128 { count = 128 }
	return strings.Repeat(nativeTitleBlank,count)+name
}
