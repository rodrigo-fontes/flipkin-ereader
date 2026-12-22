package main

import (
	"context"
	"fmt"
	"image"
	"time"
)

type readingFooterView uint8

const (
	footerBookPages readingFooterView = iota
	footerBookProgress
	footerReadingPace
	readingFooterViews
)

const readingFooterTop = height - actionHeight

var (
	readingHomeArea   = image.Rect(margin, readingFooterTop, 416, height)
	readingFooterArea = image.Rect(432, readingFooterTop, right-actionHeight-16, height)
	readingJumpButton = image.Rect(right-actionHeight, readingFooterTop, right, height)
)

func (r *reader) cycleReadingFooter(ctx context.Context) error {
	if r.focus.active() {
		r.settings = settingsFocus
		return r.show(ctx, true)
	}
	r.readingFooterView = (r.readingFooterView + 1) % readingFooterViews
	return r.redrawArea(ctx, r.screenGeometry().status())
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
	if r.book == nil || r.current < 0 || r.current >= len(r.pages) {
		return ""
	}
	switch r.readingFooterView {
	case footerBookProgress:
		progress := r.pages[r.current].progress
		if exact, ok := r.book.progressForAnchor(r.activeAnchor()); ok {
			progress = exact
		}
		return fmt.Sprintf(r.pairingText("Progresso · %d%%", "Progress · %d%%", "Progreso · %d%%"), progress.percent())
	case footerReadingPace:
		pace := r.readingPace
		if pace.book != r.book.key || pace.pages < 2 {
			count := 0
			if pace.book == r.book.key {
				count = pace.pages
			}
			return fmt.Sprintf(r.pairingText("Medindo ritmo · %d/2", "Measuring pace · %d/2", "Midiendo ritmo · %d/2"), count)
		}
		rate := float64(pace.pages) / pace.elapsed.Hours()
		return fmt.Sprintf(r.pairingText("Ritmo · %.0f telas/h", "Pace · %.0f screens/h", "Ritmo · %.0f pantallas/h"), rate)
	default:
		return fmt.Sprintf(r.pairingText("Tela %d de %d", "Screen %d of %d", "Pantalla %d de %d"), r.current+1, len(r.pages))
	}
}

func paintReadingFooter(canvas *image.Gray, style *typography, labels words, status string, pressed, locked bool) {
	g := pageGeometry{canvas.Bounds().Dx(), canvas.Bounds().Dy()}
	y := g.footerTop()
	if locked {
		paintSettingsIcon(canvas, image.Rect(margin, y+24, margin+72, y+96), iconTouchLock, ink)
		write(canvas, style.settingsDetail, margin+88, y+46, shelfText(labels, "Toque bloqueado", "Touch locked", "Toque bloqueado"), ink)
		write(canvas, style.settingsDetail, margin+88, y+90, shelfText(labels,
			"Bloqueie e acorde o aparelho para liberar.",
			"Sleep and wake the device to unlock.",
			"Bloquea y despierta el dispositivo para liberarlo."), muted)
		write(canvas, style.settingsDetail, g.w-margin-measure(style.settingsDetail, status), y+46, status, ink)
		return
	}

	paintFooterButton(canvas, style, g.home(), labels.home, pressed)
	readingFooterArea, readingJumpButton := g.status(), g.jump()
	face := style.settingsDetail
	status = ellipsis(face, status, readingFooterArea.Dx()-32)
	write(canvas, face, readingFooterArea.Max.X-16-measure(face, status), centeredBaseline(face, readingFooterArea), status, ink)

	center := image.Pt(readingJumpButton.Min.X+readingJumpButton.Dx()/2, readingJumpButton.Min.Y+readingJumpButton.Dy()/2)
	for _, dx := range []int{-24, 0, 24} {
		dot := image.Rect(center.X+dx-6, center.Y-6, center.X+dx+6, center.Y+6)
		roundedAction(canvas, dot, 6, ink)
	}
}

type readingPace struct {
	book    string
	pages   int
	elapsed time.Duration
}

func (r *reader) recordReadingPace(now time.Time) {
	elapsed := now.Sub(r.session.activity)
	if r.book == nil || r.book.key != r.session.book || elapsed < 5*time.Second ||
		elapsed >= r.deviceOptions.sessionIdleLimit() {
		return
	}
	if r.readingPace.book != r.book.key {
		r.readingPace = readingPace{book: r.book.key}
	}
	r.readingPace.elapsed += elapsed
	r.readingPace.pages++
}
