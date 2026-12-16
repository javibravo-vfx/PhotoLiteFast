package main

import (
	"errors"
	"image/jpeg"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

var sessionTurns = map[string]int{}
var savingTurn string

func markMouse(l uintptr) point {
	p := xy(l)
	if viewTurn == 0 {
		return p
	}
	x, y := viewTransform(-viewTurn).at(float64(p.X), float64(p.Y))
	return point{int32(math.Round(x)), int32(math.Round(y))}
}
func turnRaster(p *pixels, t int) *pixels {
	if p == nil || t == 0 {
		return p
	}
	w, h := turnedSize(p.w, p.h, t)
	return &pixels{w: w, h: h, origW: w, origH: h, data: rotatedBytes(p.data, p.w, p.h, t)}
}
func showTurnSave() bool { return viewTurn != 0 && canTurn() && rotationFormat(current) }
func saveTurn() {
	if !showTurnSave() || reviewBusy || copyBusy || currentPixels() == nil {
		return
	}
	if d := activeDoc(); d != nil && (len(d.Marks) > 0 || d.dirty || len(d.undo) > 0 || len(d.redo) > 0) {
		setCopyStatus("Review notes present — use Export instead", true)
		return
	}
	path, t, info := current, viewTurn, currentPixels().info
	isPNG := strings.EqualFold(filepath.Ext(path), ".png")
	warning := "JPEG will be recompressed. Metadata and color profiles may be lost."
	if isPNG {
		warning = "PNG metadata may be lost."
	}
	if call(user, "MessageBoxW", hwnd, u("Replace the original with the rotated image?\n\n"+path+"\n\n"+warning+"\nOnly the rotation is saved. No backup is created."), u("Save rotation"), 0x134) != 6 {
		return
	}
	if current != path || viewTurn != t || reviewBusy {
		return
	}
	reviewBusy = true
	savingTurn = path
	setCopyStatus("Saving rotation…", false)
	h := hwnd
	go func() {
		err := replaceTurn(path, info, func(out io.Writer) error {
			if isPNG {
				return savePNGTurn(path, out, t)
			}
			f, e := os.Open(path)
			if e != nil {
				return e
			}
			_, e = jpeg.DecodeConfig(f)
			f.Close()
			if e != nil {
				return errors.New("not a valid JPEG")
			}
			p := decodeWIC(request{path: path, full: true}, 0, 0, 0)
			if p == nil {
				return errors.New("could not decode original")
			}
			p = turnRaster(p, t)
			return encodeReview(out, p.data, p.w, p.h, exportJPEG)
		})
		r := result{review: true, reviewStatus: "Rotation saved", turnedPath: path}
		if err != nil {
			r.turnedPath = ""
			r.reviewStatus = "Not saved: " + err.Error()
		}
		results <- r
		call(user, "PostMessageW", h, doneMsg, 0, 0)
	}()
}
func reloadTurn(path string) {
	k := docKey(path)
	delete(sessionTurns, k)
	delete(reviewCrops, k)
	for q := range jobs {
		if strings.EqualFold(q.path, path) {
			discardedJobs[q] = true
		}
	}
	for q := range cache {
		if strings.EqualFold(q.path, path) {
			remove(q)
		}
	}
	for q := range bad {
		if strings.EqualFold(q.path, path) {
			delete(bad, q)
		}
	}
	if strings.EqualFold(current, path) {
		viewTurn = 0
		clearTiles()
		panX, panY = 0, 0
		inspectSample = pixelReadout{}
	}
	schedule()
	redraw()
}
