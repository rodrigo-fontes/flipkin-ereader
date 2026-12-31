package main

import (
	"context"
	"log"
	"time"
)

type bookOpenResult struct {
	index   int
	target  string
	match   *libraryContentHit
	volume  *book
	pages   []page
	err     error
	elapsed time.Duration
}

func (r *reader) cancelBookOpen() {
	if r.bookOpenCancel != nil {
		r.bookOpenCancel()
	}
	r.bookOpen, r.bookOpenCancel = nil, nil
}

func (r *reader) resumePendingBook(ctx context.Context) error {
	last := r.pendingResume
	if last == nil {
		return nil
	}
	r.pendingResume = nil
	if err := r.startBookOpen(ctx, -1, last, nil); err != nil {
		return err
	}
	select {
	case result := <-r.bookOpen:
		if err := r.finishBookOpen(ctx, result, false); err != nil {
			return err
		}
		r.reading = r.book != nil && r.saved >= 0
		r.promptResumedReminder()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *reader) startBookOpen(ctx context.Context, index int, resume *lastBook, match *libraryContentHit) error {
	library := &shelf{books: append([]shelfBook(nil), r.shelf.books...)}
	if resume != nil {
		library.last = *resume
	}
	options := r.readingOptions.normalized()
	if resume == nil {
		r.notice = ""
		r.shelfOpeningIndex = index
		if err := r.showShelf(ctx, shelfOpening, false); err != nil {
			return err
		}
		if err := r.saveReading(); err != nil {
			r.notice = r.labels.saveFailed
			return r.show(ctx, false)
		}
	} else {
		// Startup resume has no selected catalog tile to highlight.
		r.shelfOpeningIndex = -1
	}
	background, cancel := context.WithCancel(ctx)
	results := make(chan bookOpenResult, 1)
	r.bookOpen, r.bookOpenCancel = results, cancel
	go func() {
		started := time.Now()
		result := bookOpenResult{index: index, match: match}
		if resume != nil {
			result.target = resume.Path
			result.index, result.volume = library.resumeBookContext(background, resume.Path, resume.Key)
		} else {
			result.volume, result.err = openReaderBookContext(background, library.books[index].path)
		}
		if result.volume != nil {
			result.pages, result.err = preparePageMap(background, result.volume, options)
		}
		result.elapsed = time.Since(started)
		results <- result
	}()
	return nil
}

func preparePageMap(ctx context.Context, volume *book, options readingOptions) ([]page, error) {
	// Font faces carry mutable caches and belong to the goroutine using them.
	style, err := newTypography()
	if err != nil {
		return nil, err
	}
	face, _, release, err := options.openFace(style)
	if err != nil {
		return nil, err
	}
	defer release()
	return buildPageMapContext(ctx, volume, style, face, options, true)
}

func (r *reader) finishBookOpen(ctx context.Context, result bookOpenResult, redraw bool) error {
	r.cancelBookOpen()
	if result.volume == nil || result.err != nil || len(result.pages) == 0 || result.index < 0 || result.index >= len(r.shelf.books) {
		if result.err != nil {
			log.Printf("abrir EPUB: %v", result.err)
		}
		r.notice = r.labels.bookFailed
		if result.target != "" {
			r.notice = r.labels.resumeFailed
		}
		if redraw {
			return r.show(ctx, false)
		}
		return nil
	}
	entry := r.shelf.books[result.index]
	r.useBookPages(entry.path, result.volume, result.pages)
	r.recordProof("EPUB preparado em segundo plano: %d ms", result.elapsed.Milliseconds())
	if result.target != "" {
		r.finishLibraryResume(result.index, result.target)
		if redraw {
			return r.show(ctx, false)
		}
		return nil
	}
	r.shelf.selected = result.index
	if r.positionRecovery {
		r.settings = settingsPositionRecovery
		if redraw {
			return r.show(ctx, false)
		}
		return nil
	}
	if redraw {
		return r.activateShelfBookAt(ctx, result.match)
	}
	r.current, r.reading = max(r.saved, 0), true
	r.positionAtShelfMatch(result.match)
	r.promptReadingReminder()
	r.readingPending = true
	return r.saveReading()
}
