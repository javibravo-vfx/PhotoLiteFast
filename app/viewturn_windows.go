package main

var viewTurn, wheelRest int
var wheelNavigate bool

func canTurn() bool { return !reviewMode && !contactActive() && !panoramaActive() }
func rotateView(delta int) {
	applyTransform(rotateState(viewTurn, delta))
}
func applyTransform(state int) {
	if !canTurn() || currentPixels() == nil || savingTurn != "" {
		return
	}
	viewTurn = state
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

func numpadKey(v, l uintptr) bool {
	id, ok := padCommand(v, l)
	if !ok || !canTurn() || inlineEdit != 0 || current == "" {
		return false
	}
	for _, key := range []uintptr{0x10, 0x11, 0x12} {
		if call(user, "GetKeyState", key)&0x8000 != 0 {
			return false
		}
	}
	if l&(1<<30) == 0 || id == 12 || id == 13 {
		runPad(id)
	}
	return true
}

func runPad(id uintptr) {
	if !canTurn() || dragging || savingTurn != "" {
		return
	}
	switch id {
	case 0:
		toggleFull()
	case 1, 2:
		fitEnabled = id == 1
		hdrFillEnabled = id == 2
		resetZoom()
	case 3:
		if !actualEnabled {
			toggleActual()
		}
	case 4, 8:
		applyTransform(flipState(viewTurn, id == 8))
	case 5:
		applyTransform(0)
		fitEnabled = false
		hdrFillEnabled = false
		resetZoom()
	case 6:
		rotateView(2)
	case 7:
		rotateView(-1)
	case 9:
		rotateView(1)
	case 10:
		centerImage()
	case 11:
		saveTurn()
	case 12:
		action("plus")
	case 13:
		action("minus")
	}
}

func appendTransformMenu(parent uintptr) {
	if !canTurn() || currentPixels() == nil {
		return
	}
	menu := call(user, "CreatePopupMenu")
	if menu == 0 {
		return
	}
	for _, item := range []struct {
		id    uintptr
		label string
	}{
		{7, "Rotate left 90°\tNum 7"}, {9, "Rotate right 90°\tNum 9"}, {6, "Rotate 180°\tNum 6"},
		{4, "Flip horizontal\tNum 4"}, {8, "Flip vertical\tNum 8"}, {5, "Reset transform and zoom\tNum 5"},
		{0, ""}, {1, "Fit\tNum 1"}, {2, "Fill\tNum 2"}, {3, "Actual size\tNum 3"}, {10, "Center\tNum ."},
		{12, "Zoom in\tNum +"}, {13, "Zoom out\tNum - "}, {0, "Fullscreen\tNum 0"},
		{0, ""}, {11, "Save transform…\tNum Enter"},
	} {
		if item.label == "" {
			call(user, "AppendMenuW", menu, 0x800, 0, 0)
			continue
		}
		flags := uintptr(0)
		if item.id == 11 && (!showTurnSave() || reviewBusy || copyBusy) {
			flags = 1
		}
		call(user, "AppendMenuW", menu, flags, 100+item.id, u(item.label))
	}
	if call(user, "AppendMenuW", parent, 0x10, menu, u("Transform")) == 0 {
		call(user, "DestroyMenu", menu)
	}
}
