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
	footerBookProgress readingFooterView = iota
	footerChapterPages
	footerChapterTime
	footerBookTime
	readingFooterViews
)

const readingFooterTop = height - actionHeight

var (
	readingHomeArea   = image.Rect(margin, readingFooterTop, 416, height)
	readingFooterArea = image.Rect(432, readingFooterTop, right-actionHeight-16, height)
	readingJumpButton = image.Rect(right-actionHeight, readingFooterTop, right, height)
)

func (r *reader) readingFooterWarning() bool {
	return (r.notice == r.labels.saveFailed && r.notice != "") || r.readingWarning != ""
}

func (r *reader) redrawReadingFooter(ctx context.Context) error {
	if r.touchLocked {
		return r.redrawArea(ctx, image.Rect(margin, readingFooterTop, right, height))
	}
	return r.redrawArea(ctx, readingFooterArea)
}

func (r *reader) cycleReadingFooter(ctx context.Context) error {
	if r.focus.active() {
		r.settings = settingsFocus
		return r.show(ctx, true)
	}
	r.readingFooterView = (r.readingFooterView + 1) % readingFooterViews
	return r.redrawArea(ctx, readingFooterArea)
}

func (r *reader) readingFooter() string {
	if r.notice == r.labels.saveFailed && r.notice != "" {
		return r.pairingText("Posição ainda não salva", "Position still unsaved", "Posición aún sin guardar")
	}
	if r.readingWarning != "" {
		return r.readingWarning
	}
	if r.focus.active() {
		return r.focusFooter(time.Now())
	}
	if r.readingFooterView == footerBookProgress {
		return ""
	}

	chapter := r.pages[r.current].chapter
	end := sort.Search(len(r.pages), func(i int) bool { return r.pages[i].chapter > chapter })
	remaining := end - r.current
	if r.readingFooterView == footerChapterPages {
		start := sort.Search(end, func(i int) bool { return r.pages[i].chapter >= chapter })
		return fmt.Sprintf(r.pairingText("Capítulo · %d / %d", "Chapter · %d / %d", "Capítulo · %d / %d"),
			r.current-start+1, end-start)
	}

	bookTime := r.readingFooterView == footerBookTime
	if bookTime {
		remaining = len(r.pages) - r.current
	}
	if remaining == 1 {
		if bookTime {
			return r.pairingText("Fim do livro", "End of book", "Fin del libro")
		}
		return r.pairingText("Fim do capítulo", "End of chapter", "Fin del capítulo")
	}

	pace := r.session
	if r.book == nil || r.book.key != pace.book || pace.timedPages < 2 {
		return r.pairingText("Medindo ritmo…", "Measuring pace…", "Midiendo ritmo…")
	}

	duration := pace.pageReadingTime / time.Duration(pace.timedPages) * time.Duration(remaining)
	minutes := (duration + time.Minute - 1) / time.Minute
	if bookTime {
		if minutes >= 60 {
			return fmt.Sprintf(r.pairingText("~%d h %02d min no livro", "~%d h %02d min in book", "~%d h %02d min del libro"), minutes/60, minutes%60)
		}
		return fmt.Sprintf(r.pairingText("~%d min no livro", "~%d min in book", "~%d min del libro"), minutes)
	}
	return fmt.Sprintf(r.pairingText("~%d min no capítulo", "~%d min in chapter", "~%d min del capítulo"), minutes)
}

func paintReadingFooter(canvas *image.Gray, style *typography, labels words, status string, pressed, locked, warning bool) {
	if locked {
		paintSettingsIcon(canvas, image.Rect(margin, 1584, margin+72, 1656), iconTouchLock, ink)
		headline := shelfText(labels, "Toque bloqueado", "Touch locked", "Toque bloqueado")
		if warning {
			headline = status
		}
		write(canvas, style.settingsDetail, margin+88, 1606, headline, ink)
		write(canvas, style.settingsDetail, margin+88, 1650, shelfText(labels,
			"Bloqueie e acorde o aparelho para liberar.",
			"Sleep and wake the device to unlock.",
			"Bloquea y despierta el dispositivo para liberarlo."), muted)
		if !warning {
			write(canvas, style.settingsDetail, right-measure(style.settingsDetail, status), 1606, status, ink)
		}
		return
	}

	paintFooterButton(canvas, style, readingHomeArea, labels.home, pressed)
	face := style.settingsDetail
	status = ellipsis(face, status, readingFooterArea.Dx()-32)
	write(canvas, face, readingFooterArea.Max.X-16-measure(face, status), centeredBaseline(face, readingFooterArea), status, ink)

	center := image.Pt(readingJumpButton.Min.X+readingJumpButton.Dx()/2, readingJumpButton.Min.Y+readingJumpButton.Dy()/2)
	for _, dx := range []int{-24, 0, 24} {
		dot := image.Rect(center.X+dx-6, center.Y-6, center.X+dx+6, center.Y+6)
		roundedAction(canvas, dot, 6, ink)
	}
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
