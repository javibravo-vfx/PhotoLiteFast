//go:build windows

package main

var reviewView = newReviewVisibility()

type notesRequest struct {
	path       string
	generation uint64
}
type notesResult struct {
	notesRequest
	doc *reviewDoc
	err error
}

var notesQueue chan notesRequest

func annotationsVisible() bool { return reviewView.visible(reviewMode, activeDoc()) }

// Keep at most one pending request. Rapid arrow-key navigation never starts
// a goroutine or a filesystem read for every skipped image.
func requestNotes() {
	if current == "" || !reviewView.show || activeDoc() != nil || shutting {
		return
	}
	if notesQueue == nil {
		notesQueue = make(chan notesRequest, 1)
		h := hwnd
		go func(q <-chan notesRequest) {
			for req := range q {
				d, e := readNotes(req.path)
				results <- result{notes: &notesResult{req, d, e}}
				call(user, "PostMessageW", h, doneMsg, 0, 0)
			}
		}(notesQueue)
	}
	select {
	case <-notesQueue:
	default:
	}
	notesQueue <- notesRequest{currentReviewPath(), reviewView.generation}
}

func receiveNotes(r notesResult) {
	// Never replace a document that was loaded/edited synchronously in Review mode.
	if !reviewView.accepts(r.generation) || docKey(r.path) != docKey(currentReviewPath()) || activeDoc() != nil {
		return
	}
	if r.err != nil {
		setCopyStatus("Could not read review notes", true)
		return
	}
	if r.doc != nil {
		k := docKey(currentReviewPath())
		reviewDocs[k] = r.doc
		reviewPaths[k] = currentReviewPath()
	}
}

func toggleNotesVisibility() {
	if current == "" {
		return
	}
	if reviewMode {
		toggleReview()
		return
	}
	reviewView.toggle()
	requestNotes()
	redraw()
}
func toggleAutoNotes() {
	reviewView.toggleAuto()
	if !reviewMode {
		requestNotes()
	}
	redraw()
}
