package main

import (
	"context"
	"fmt"
	"image"
	"sort"
	"time"
)

type readingFooterView uint8

const (
	footerChapterTime readingFooterView = iota
	footerBookProgress
	footerChapterPages
	readingFooterViews
)

var readingFooterArea = image.Rect(792, footerActionY, right, footerActionY+actionHeight)

type readingFooterStatus struct {
	title string
	value string
}

func (r *reader) cycleReadingFooter(ctx context.Context) error {
	r.readingFooterView = (r.readingFooterView + 1) % readingFooterViews
	return r.redrawArea(ctx, readingFooterArea)
}

func (r *reader) readingFooter() readingFooterStatus {
	if r.readingFooterView == footerBookProgress {
		return readingFooterStatus{}
	}

	chapter := r.pages[r.current].chapter
	end := sort.Search(len(r.pages), func(i int) bool { return r.pages[i].chapter > chapter })
	remaining := end - r.current
	if r.readingFooterView == footerChapterPages {
		start := sort.Search(end, func(i int) bool { return r.pages[i].chapter >= chapter })
		return readingFooterStatus{
			r.pairingText("Páginas do capítulo", "Chapter pages", "Páginas del capítulo"),
			fmt.Sprintf("%d / %d", r.current-start+1, end-start),
		}
	}

	status := readingFooterStatus{title: r.pairingText("Tempo no capítulo", "Chapter time", "Tiempo del capítulo")}
	if remaining == 1 {
		status.value = r.pairingText("Fim do capítulo", "End of chapter", "Fin del capítulo")
		return status
	}

	pace := r.session
	if r.book == nil || r.book.key != pace.book || pace.timedPages < 2 {
		status.value = r.pairingText("Medindo ritmo…", "Measuring pace…", "Midiendo ritmo…")
		return status
	}

	duration := pace.pageReadingTime / time.Duration(pace.timedPages) * time.Duration(remaining)
	minutes := (duration + time.Minute - 1) / time.Minute
	status.value = fmt.Sprintf(r.pairingText("~ %d min restantes", "~ %d min left", "~ Quedan %d min"), minutes)
	return status
}

func (r *reader) recordReadingPace(now time.Time) {
	session := &r.session
	elapsed := now.Sub(session.activity)
	if r.book != nil && r.book.key == session.book && elapsed >= 5*time.Second &&
		elapsed < r.deviceOptions.sessionIdleLimit() {
		session.pageReadingTime += elapsed
		session.timedPages++
	}
}
