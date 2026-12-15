//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var pdfPage, pdfPageCount int
var pdfErrorDetail string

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
	p, _ := pdfDecodeDetailed(ctx, q, limit, maxW, maxH)
	return p
}

func pdfDecodeDetailed(ctx context.Context, q request, limit, maxW, maxH int) (*pixels, string) {
	// Prefer PDFium, which has no dependency on Windows.Storage or WinRT PDF.
	// On failure, give the original native engine a chance. Errors remain
	// visible instead of silently classifying every failure as "codec missing".
	p, err := pdfRenderWith(ctx, q, limit, maxW, maxH, true)
	if err == nil {
		return p, ""
	}
	if ctx.Err() != nil {
		return nil, ctx.Err().Error()
	}
	native, nativeErr := pdfRenderWith(ctx, q, limit, maxW, maxH, false)
	if nativeErr == nil {
		return native, ""
	}
	return nil, "PDFium: " + err.Error() + "\nWindows PDF: " + nativeErr.Error()
}

func pdfWorkerError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		msg := strings.Join(strings.Fields(string(exit.Stderr)), " ")
		// Report only bounded helper diagnostics, not entire document paths.
		if len(msg) > 160 {
			msg = msg[:160]
		}
		if msg != "" {
			return fmt.Errorf("%s (code %d)", msg, exit.ExitCode())
		}
		return fmt.Errorf("worker exit code 0x%08X", uint32(exit.ExitCode()))
	}
	if os.IsNotExist(err) {
		return errors.New("PDF helper not found in portable folder")
	}
	return errors.New("could not start PDF helper: " + err.Error())
}

func pdfRenderWith(ctx context.Context, q request, limit, maxW, maxH int, pdfium bool) (*pixels, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	name, output := "PhotoLiteFastPDF.exe", "page.png"
	if pdfium {
		name, output = "PhotoLiteFastPDFium.exe", "page.bgra"
	}
	helper := filepath.Join(filepath.Dir(exe), name)
	if _, err = os.Stat(helper); err != nil {
		return nil, errors.New(name + " missing or inaccessible")
	}
	dir, err := os.MkdirTemp("", "PhotoLiteFastPDF-")
	if err != nil {
		return nil, errors.New("could not create PDF temporary directory")
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, output)
	if !pdfium {
		f, e := os.Create(out)
		if e != nil {
			return nil, e
		}
		if e = f.Close(); e != nil {
			return nil, e
		}
	}
	w, h := pdfRenderBounds(q.full, limit, maxW, maxH)
	// The worker is bounded and starts only for explicit PDF pages.
	cmd := exec.CommandContext(ctx, helper, q.path, strconv.Itoa(q.pdfPage),
		strconv.Itoa(pdfFullLimit), strconv.Itoa(w), strconv.Itoa(h), out)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	metadata, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, pdfWorkerError(err)
	}
	var count, ow, oh, rw, rh int
	if n, e := fmt.Sscan(string(metadata), &count, &ow, &oh, &rw, &rh); e != nil || n != 5 ||
		count < 1 || q.pdfPage < 0 || q.pdfPage >= count || ow < 1 || oh < 1 ||
		ow > pdfFullLimit || oh > pdfFullLimit || rw < 1 || rh < 1 || rw > w || rh > h {
		return nil, errors.New("invalid page metadata returned by worker")
	}
	var p *pixels
	if pdfium {
		// Direct opaque BGRA pixels: no PNG re-encoding or codec dependency.
		f, e := os.Open(out)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		size := int64(rw) * int64(rh) * 4
		info, e := f.Stat()
		if e != nil || info.Size() != size {
			return nil, errors.New("invalid PDF pixel buffer size")
		}
		data := make([]byte, int(size))
		if _, e = io.ReadFull(f, data); e != nil {
			return nil, errors.New("incomplete PDF pixel buffer")
		}
		p = &pixels{w: rw, h: rh, data: data}
	} else {
		p = decodeWIC(request{path: out, full: true}, 0, 0, 0)
		// Some Windows PDF implementations round the raster dimensions.
		// Accept a valid image within the bounded target, with actual raster
		// dimensions and stable logical page coordinates.
		if p == nil || p.w < 1 || p.h < 1 || p.w > w+1 || p.h > h+1 {
			return nil, errors.New("Windows PDF raster could not be decoded")
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	p.origW, p.origH, p.pdfCount = ow, oh, count
	p.fileSize = -1
	return sdrPixels(q, p), nil
}

// Closing or switching documents cancels obsolete renders. Page navigation
// keeps nearby renders alive for the page cache.
func cancelPDFJobs() {
	closeActivePDF()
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

func pdfTarget() int {
	if pendingPDFPage >= 0 {
		return pendingPDFPage
	}
	return pdfPage
}

func setPDFPage(page int) {
	if !isPDF(current) || page < 0 || page >= pdfPageCount {
		return
	}
	if activePDF != nil {
		activePDF.wanted.Store(int32(page))
	}
	if parallelPDF != nil {
		parallelPDF.wanted.Store(int32(page))
	}
	pendingPDFPage = -1
	if page == pdfPage {
		redraw()
		return
	}
	// Keep the displayed image, page number and annotation identity together
	// until the requested preview is ready. Fast wheel events replace the target.
	target := req(current, false)
	target.pdfPage = page
	if !reviewMode && !contactActive() && currentPixels() != nil && cache[target] == nil && !bad[target] {
		pendingPDFPage = page
		schedule()
		redraw()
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
	if page > pdfPage {
		pdfDirection = 1
	} else {
		pdfDirection = -1
	}
	pdfPage = page
	pdfErrorDetail = ""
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
	return pdfTarget() > 0, pdfTarget()+1 < pdfPageCount
}
