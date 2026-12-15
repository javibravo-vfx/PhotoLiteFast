//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

var pdfPage, pdfPageCount int

// Cancellation is only allocated for PDF decoding, never normal image loads.
// All subprocesses are bounded and their temporary raster is removed.
var pdfJobs = struct {
	sync.Mutex
	active map[request]context.CancelFunc
}{}

func pdfDecode(q request, limit, maxW, maxH int) *pixels {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	return pdfDecodeContext(ctx, q, limit, maxW, maxH)
}

func pdfDecodeContext(ctx context.Context, q request, limit, maxW, maxH int) *pixels {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	helper := filepath.Join(filepath.Dir(exe), "PhotoLiteFastPDF.exe")
	dir, err := os.MkdirTemp("", "PhotoLiteFastPDF-")
	if err != nil {
		return nil
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "page.png")
	f, err := os.Create(out)
	if err != nil {
		return nil
	}
	if f.Close() != nil {
		return nil
	}
	w, h := pdfRenderBounds(q.full, limit, maxW, maxH)
	cmd := exec.CommandContext(ctx, helper, q.path, strconv.Itoa(q.pdfPage),
		strconv.Itoa(pdfFullLimit), strconv.Itoa(w), strconv.Itoa(h), out)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	metadata, err := cmd.Output()
	if err != nil || ctx.Err() != nil {
		return nil
	}
	var count, ow, oh, rw, rh int
	if n, e := fmt.Sscan(string(metadata), &count, &ow, &oh, &rw, &rh); e != nil || n != 5 ||
		count < 1 || q.pdfPage < 0 || q.pdfPage >= count || ow < 1 || oh < 1 ||
		ow > pdfFullLimit || oh > pdfFullLimit || rw < 1 || rh < 1 || rw > w || rh > h {
		return nil
	}
	// Use the existing WIC loader and Direct2D texture path for PDF pixels.
	p := decodeWIC(request{path: out, full: true}, 0, 0, 0)
	if p == nil || p.w != rw || p.h != rh || ctx.Err() != nil {
		return nil
	}
	p.origW, p.origH, p.pdfCount = ow, oh, count
	p.fileSize = -1
	p.info, _ = os.Stat(q.path)
	if p.info != nil {
		p.fileSize = p.info.Size()
	}
	return sdrPixels(q, p)
}

// A page change immediately cancels obsolete foreground PDF renders. Do not
// mark canceled requests as failed or publish their late pixels.
func cancelPDFJobs() {
	pdfJobs.Lock()
	defer pdfJobs.Unlock()
	for q := range jobs {
		if isPDF(q.path) {
			discardedJobs[q] = true
		}
	}
	for _, cancel := range pdfJobs.active {
		cancel()
	}
}

func pdfJobContext(q request) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	pdfJobs.Lock()
	if pdfJobs.active == nil {
		pdfJobs.active = make(map[request]context.CancelFunc)
	}
	pdfJobs.active[q] = cancel
	pdfJobs.Unlock()
	return ctx, func() {
		cancel()
		pdfJobs.Lock()
		delete(pdfJobs.active, q)
		pdfJobs.Unlock()
	}
}

func currentReviewPath() string {
	if isPDF(current) {
		return pdfReviewPath(current, pdfPage)
	}
	return current
}

func setPDFPage(page int) {
	if !isPDF(current) || page < 0 || page >= pdfPageCount || page == pdfPage {
		return
	}
	if contactActive() {
		closeContact()
	}
	if reviewTool == "crop" {
		finishCrop(false)
	}
	finishInline(true)
	cancelMark()
	cancelPDFJobs()
	pdfPage = page
	selectedIndex = -1
	selectedGroup = nil
	reviewView.open()
	if reviewMode {
		doc()
	} else {
		requestNotes()
	}
	clearTiles()
	inspectSample = pixelReadout{}
	zoom, panX, panY = 1, 0, 0
	actualEnabled = false
	idleFull = false
	delete(bad, req(current, false))
	schedule()
	redraw()
}

func pdfNavBounds() (bool, bool) {
	return pdfPage > 0, pdfPage+1 < pdfPageCount
}
