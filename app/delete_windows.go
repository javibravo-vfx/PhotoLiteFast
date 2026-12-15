//go:build windows

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var folderScanPending bool
var folderDir, scanAnchor string
var scanExcluded = map[string]bool{}
var discardedJobs = map[request]bool{}
var pendingDeletes = map[string]bool{}
var deleteQueue []deleteRequest
var deleteRunning, closeAfterDelete bool

type deleteRequest struct {
	path    string
	info    os.FileInfo
	network bool
}
type deleteResult struct {
	path    string
	outcome recycleOutcome
	network bool
}

func deleteImage() {
	if isPDF(current) {setCopyStatus("PDF deletion is disabled in this preview",true);return}
	if panoramaActive() || contactActive() {setCopyStatus("Return to 2D view before deleting the file",true);return}
	if current == "" || reviewMode || pendingDeletes[docKey(current)] || closeAfterDelete {
		return
	}
	if copyBusy || reviewBusy {
		setCopyStatus("Wait for the copy or export to finish", true)
		return
	}
	// Do not delete a different file while the previous frame is still visible.
	if displayed != "" && !strings.EqualFold(displayed, current) && currentPixels() == nil {
		setCopyStatus("Wait for the current image to appear", true)
		return
	}
	path := current
	job := deleteRequest{path: path}
	if p := currentPixels(); p != nil {
		job.info = p.info
	}
	job.network = isNetworkDeletePath(path)
	if job.network {
		// Confirm before queuing a permanent operation. The default is No.
		// Never infer consent from a failed local recycle operation.
		if job.info == nil {
			setCopyStatus("Wait for the current image to load", true)
			return
		}
		message := "Are you sure you want to permanently delete this file?\n\n" + path +
			"\n\nNetwork files cannot normally be moved to the Windows Recycle Bin." +
			"\nThe matching review JSON, if present, will also be deleted."
		if call(user, "MessageBoxW", hwnd, u(message), u("Delete File"), 0x4|0x30|0x100) != 6 {
			return
		}
		if !strings.EqualFold(current, path) || pendingDeletes[docKey(path)] || closeAfterDelete {
			return
		}
	}
	k := docKey(path)
	pendingDeletes[k] = true
	if folderScanPending {
		scanExcluded[k] = true
		scanAnchor = path
	}
	deleteQueue = append(deleteQueue, job)
	if job.network {
		// Keep the current image visible until deletion is verified.
		setCopyStatus("Deleting network file…", false)
		startNextDelete()
		return
	}
	advanceDeletedImage(path)
	setCopyStatus("Moving to Recycle Bin…", false)
	startNextDelete()
}

// Preserve the existing instant local delete behavior.
func advanceDeletedImage(path string) {
	for q := range cache {
		if q.path == path {
			remove(q)
		}
	}
	for q := range bad {
		if q.path == path {
			delete(bad, q)
		}
	}
	for q := range jobs {
		if q.path == path {
			discardedJobs[q] = true
		}
	}
	clearTiles()
	if dragging {
		dragging = false
		call(user, "ReleaseCapture")
	}
	displayed = ""
	files, index = afterDelete(files, path)
	index = availableDeleteIndex(files, index, pendingDeletes)
	if index >= 0 {
		showPath(files[index])
	} else {
		clearImageView()
	}
	redraw()
}

// Serialize native recycle calls; the COM progress sink is shared. If WIC is
// still reading a file, let that read finish before asking Windows to move it.
func startNextDelete() {
	if deleteRunning || len(deleteQueue) == 0 {
		return
	}
	job := deleteQueue[0]
	for q := range jobs {
		if q.path == job.path {
			return
		}
	}
	deleteQueue = deleteQueue[1:]
	deleteRunning = true
	h := hwnd
	go func() {
		var out recycleOutcome
		if job.network {
			out = permanentDeletePair(job.path, job.info, deleteNetworkFile)
		} else {
			out = recyclePair(job.path, job.info, func(path string) bool { return recycleOnly(path, h) })
		}
		results <- result{deletion: &deleteResult{path: job.path, outcome: out, network: job.network}}
		call(user, "PostMessageW", h, doneMsg, 0, 0)
	}()
}

func receiveDeletion(r *deleteResult) {
	deleteRunning = false
	k := docKey(r.path)
	delete(pendingDeletes, k)
	if r.outcome.imageGone {
		if r.network {
			if folderScanPending && strings.EqualFold(folderDir, filepath.Dir(r.path)) {
				scanExcluded[k] = true
			}
			if strings.EqualFold(current, r.path) {
				advanceDeletedImage(r.path)
			} else {
				// The user navigated elsewhere during the background delete.
				for q := range cache {
					if q.path == r.path {
						remove(q)
					}
				}
				if strings.EqualFold(folderDir, filepath.Dir(r.path)) {
					files, _ = afterDelete(files, r.path)
					index = -1
					for i, p := range files {
						if strings.EqualFold(p, current) {
							index = i
							break
						}
					}
				}
			}
		}
		delete(reviewDocs, k)
		delete(reviewPaths, k)
	} else {
		delete(scanExcluded, k)
		// Restore failed deletions in the current folder without disrupting
		// the image the user has navigated to in the meantime.
		if strings.EqualFold(folderDir, filepath.Dir(r.path)) {
			found := false
			for _, p := range files {
				if strings.EqualFold(p, r.path) {
					found = true
					break
				}
			}
			if !found {
				files = append(files, r.path)
				sort.Slice(files, func(i, j int) bool { return natural(filepath.Base(files[i]), filepath.Base(files[j])) })
			}
			if current == "" {
				showPath(r.path)
			} else {
				for i, p := range files {
					if strings.EqualFold(p, current) {
						index = i
						break
					}
				}
			}
		}
	}
	if r.outcome.message != "" {
		closeAfterDelete = false
		setCopyStatus(r.outcome.message, true)
		if r.network {
			call(user, "MessageBoxW", hwnd, u(r.outcome.message + "\n\n" + r.path), u("Delete File"), 0x30)
		}
	} else if len(pendingDeletes) == 0 {
		if r.network {
			setCopyStatus("Network file deleted", true)
		} else if copyStatus == "Moving to Recycle Bin…" {
			setCopyStatus("Moved to Recycle Bin", true)
		}
	}
	startNextDelete()
	if len(pendingDeletes) == 0 && closeAfterDelete {
		closeAfterDelete = false
		call(user, "PostMessageW", hwnd, 0x10, 0, 0)
	}
}

func clearImageView() {
	finishInline(false)
	cancelMark()
	if dragging {
		dragging = false
		call(user, "ReleaseCapture")
	}
	current, displayed = "", ""
	index = -1
	reviewMode = false
	reviewView.open()
	selectedIndex = -1
	selectedGroup = nil
	zoom, panX, panY = 1, 0, 0
	actualEnabled = false
	idleFull = false
	call(user, "KillTimer", hwnd, 1)
	hideTitleLabel()
	resizeCanvas()
	redraw()
}

// A native IFileOperation progress sink refuses any non-recycling delete.
// Static storage remains valid for the duration of all COM callbacks.
var recycleInit sync.Once
var sinkVtable [19]uintptr
var recycleSink struct {
	vtable   uintptr
	refs     uint32
	recycled uint32
}
var iidSink = guid{0x04b0f1a7, 0x9490, 0x44bc, [8]byte{0x96, 0xe1, 0x42, 0x96, 0xa3, 0x12, 0x52, 0xe2}}
var iidUnknown = guid{0, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}

const eAbort uintptr = 0x80004004

func initRecycleSink() {
	cb := syscall.NewCallback
	noop := cb(func(_ uintptr) uintptr { return 0 })
	for i := range sinkVtable {
		sinkVtable[i] = noop
	}
	// FinishOperations, rename/move/copy/new and progress callbacks.
	sinkVtable[4] = cb(func(_, _ uintptr) uintptr { return 0 })
	sinkVtable[5] = cb(func(_, _, _, _ uintptr) uintptr { return 0 })
	sinkVtable[6] = cb(func(_, _, _, _, _, _ uintptr) uintptr { return 0 })
	for _, i := range []int{7, 9} {
		sinkVtable[i] = cb(func(_, _, _, _, _ uintptr) uintptr { return 0 })
	}
	for _, i := range []int{8, 10} {
		sinkVtable[i] = cb(func(_, _, _, _, _, _, _ uintptr) uintptr { return 0 })
	}
	sinkVtable[13] = cb(func(_, _, _, _ uintptr) uintptr { return 0 })
	sinkVtable[14] = cb(func(_, _, _, _, _, _, _, _ uintptr) uintptr { return 0 })
	sinkVtable[15] = cb(func(_, _, _ uintptr) uintptr { return 0 })
	sinkVtable[0] = cb(func(self, iid, out uintptr) uintptr {
		if out == 0 {
			return 0x80004003
		}
		dst := (*uintptr)(unsafe.Pointer(out))
		*dst = 0
		if iid == 0 {
			return 0x80004003
		}
		id := *(*guid)(unsafe.Pointer(iid))
		if id != iidSink && id != iidUnknown {
			return 0x80004002
		}
		*dst = self
		atomic.AddUint32(&recycleSink.refs, 1)
		return 0
	})
	sinkVtable[1] = cb(func(_ uintptr) uintptr { return uintptr(atomic.AddUint32(&recycleSink.refs, 1)) })
	sinkVtable[2] = cb(func(_ uintptr) uintptr { return uintptr(atomic.AddUint32(&recycleSink.refs, ^uint32(0))) })
	sinkVtable[11] = cb(func(_, flags, _ uintptr) uintptr {
		if flags&0x80 == 0 {
			return eAbort
		}
		return 0
	})
	sinkVtable[12] = cb(func(_, flags, _, hr, created uintptr) uintptr {
		if flags&0x80 != 0 && !failed(hr) && created != 0 {
			atomic.StoreUint32(&recycleSink.recycled, 1)
		}
		return 0
	})
	recycleSink.vtable = uintptr(unsafe.Pointer(&sinkVtable[0]))
}

func recycleOnly(path string, owner uintptr) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if failed(call(ole, "CoInitializeEx", 0, 2)) {
		return false
	}
	defer call(ole, "CoUninitialize")
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	cls := guid{0x3ad05575, 0x8857, 0x4850, [8]byte{0x92, 0x77, 0x11, 0xb8, 0x5b, 0xdb, 0x8e, 0x09}}
	iid := guid{0x947aab5f, 0x0a5c, 0x4c13, [8]byte{0xb4, 0xd6, 0x4b, 0xf7, 0x83, 0x6f, 0xc9, 0xf8}}
	itemIID := guid{0x43826d1e, 0xe718, 0x42ee, [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	var op, item uintptr
	if failed(call(ole, "CoCreateInstance", uintptr(unsafe.Pointer(&cls)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&op)))) || op == 0 {
		return false
	}
	defer com(op, 2)
	if failed(call(shell, "SHCreateItemFromParsingName", uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&itemIID)), uintptr(unsafe.Pointer(&item)))) || item == 0 {
		return false
	}
	defer com(item, 2)
	// FOFX_RECYCLEONDELETE, EARLYFAILURE, NOERRORUI, NOCONFIRMATION, SILENT,
	// NO_CONNECTED_ELEMENTS. Never fall back to os.Remove or permanent delete.
	const flags = 0x80000 | 0x100000 | 0x400 | 0x10 | 4 | 0x2000 | 0x40
	if failed(com(op, 5, flags)) || failed(com(op, 9, owner)) {
		return false
	}
	recycleInit.Do(initRecycleSink)
	atomic.StoreUint32(&recycleSink.refs, 1)
	atomic.StoreUint32(&recycleSink.recycled, 0)
	if failed(com(op, 18, item, uintptr(unsafe.Pointer(&recycleSink)))) {
		return false
	}
	hr := com(op, 21)
	var aborted uint32
	if failed(com(op, 22, uintptr(unsafe.Pointer(&aborted)))) || failed(hr) || aborted != 0 {
		return false
	}
	if atomic.LoadUint32(&recycleSink.recycled) == 0 {
		return false
	}
	_, err = os.Lstat(path)
	return os.IsNotExist(err)
}
