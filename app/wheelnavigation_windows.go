//go:build windows

package main

var wheelNavigate bool
var wheelRemainder int

func toggleWheelNavigation() {
	wheelNavigate = !wheelNavigate
	wheelRemainder = 0
	// Persist in the existing portable settings file, without extra startup IO.
	latestWindowState.WheelNavigate = wheelNavigate
	queueWindowState(hwnd)
	redraw()
}

func handleWheelNavigation(w uintptr) bool {
	if !wheelNavigate || w&8 != 0 {
		wheelRemainder = 0
		return false
	}
	if dragging || cropDragging || draft != nil || erasing || marqueeActive || groupMoving {
		return true
	}
	steps, rest := navigationWheelDelta(wheelRemainder, int(int16(w>>16)))
	wheelRemainder = rest
	if steps != 0 {
		if isPDF(current) {
			setPDFPage(max(0, min(pdfPageCount-1, pdfTarget()+steps)))
		} else {
			if index >= 0 && len(files) > 0 {
				d := max(0, min(len(files)-1, index+steps)) - index
				if d != 0 {
					step(d)
				}
			}
		}
	}
	return true
}
