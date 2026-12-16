package main

var viewTurn, wheelRest int
var wheelNavigate bool

func canTurn() bool { return !reviewMode && !contactActive() && !panoramaActive() }
func rotateView(delta int) {
	if !canTurn() || currentPixels() == nil || savingTurn != "" {
		return
	}
	viewTurn = (viewTurn + delta) & 3
	if viewTurn == 0 {
		delete(sessionTurns, docKey(current))
	} else {
		sessionTurns[docKey(current)] = viewTurn
	}
	panX, panY = 0, 0
	clearInspector()
	schedule()
	redraw()
}
func viewTransform(turn int) viewMatrix {
	return turnMatrix(turn, float64(cw)/2+panX, float64(ch)/2+panY)
}
func viewDimensions(p *pixels) (int, int) {
	w, h := viewAnchorSize(p)
	if viewTurn&1 != 0 {
		return h, w
	}
	return w, h
}
func navigateWheel(w uintptr) bool {
	if !wheelNavigate || w&8 != 0 || contactActive() || panoramaActive() {
		wheelRest = 0
		return false
	}
	if dragging || cropDragging || draft != nil || erasing || marqueeActive || groupMoving {
		return true
	}
	d, r := wheelSteps(wheelRest, int(int16(w>>16)))
	wheelRest = r
	if d != 0 && index >= 0 && len(files) > 0 {
		j := max(0, min(len(files)-1, index+d))
		if j != index {
			direction = 1
			if j < index {
				direction = -1
			}
			showPath(files[j])
		}
	}
	return true
}
