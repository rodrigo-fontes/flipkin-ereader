package main

import (
	"log"
	"time"
)

type pageSaveResult struct {
	file string
	at   anchor
	err  error
}

func (r *reader) canDeferPageSave() bool {
	return r.deferPageSave && r.reading && r.saved >= 0 && r.book != nil && r.shelf != nil &&
		r.shelf.last.Path == r.bookPath && r.shelf.last.Key == r.book.key
}

func (r *reader) startPageSave(now time.Time, write func(string, anchor) error) {
	if !r.canDeferPageSave() || !r.readingPending || r.pageSaveWork != nil || r.pageSaveDue.IsZero() || now.Before(r.pageSaveDue) {
		return
	}
	file, at := r.position, r.activeAnchor()
	results := make(chan pageSaveResult, 1)
	r.pageSaveWork, r.pageSaveDue = results, time.Time{}
	go func() { results <- pageSaveResult{file, at, write(file, at)} }()
}

func (r *reader) finishPageSave(result pageSaveResult) {
	r.pageSaveWork = nil
	if result.file != r.position || r.book == nil {
		return
	}
	if result.err != nil {
		log.Print("não foi possível gravar a posição de leitura")
		r.notice = r.labels.saveFailed
		return
	}
	r.saved = findPage(r.pages, r.book.chapters, result.at)
	if r.activeAnchor() == result.at {
		r.readingPending, r.readingAnchorPending = false, false
		r.pageSaveDue = time.Time{}
	}
	r.updateShelfProgress()
	if r.notice == r.labels.saveFailed {
		r.notice = ""
	}
}
