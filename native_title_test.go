package main

import (
	"strings"
	"testing"
	"unicode"
)

func TestNativeTitlePadding(t *testing.T) {
	name := "el_arrabal_frente.png"
	for _, tc := range []struct{ center,left,right,nameWidth,blankWidth,want int }{
		{750,40,1300,150,8,79},
		{360,40,520,460,8,2},
		{360,40,520,500,8,0},
		{750,40,1300,150,0,0},
		{2000,40,3900,150,8,128},
	} {
		got := nativeTitlePadding(name,tc.center,tc.left,tc.right,tc.nameWidth,tc.blankWidth)
		if got != strings.Repeat(nativeTitleBlank,tc.want)+name { t.Fatalf("unexpected padding: %q for %+v",got,tc) }
	}
	if unicode.IsSpace([]rune(nativeTitleBlank)[0]) { t.Fatal("padding must not be whitespace") }
}
