package main

import (
	"context"
	"fmt"
	"image"
	"time"
)

var (
	jumpFocus    = image.Rect(448, 1512, 816, 1632)
	focusTargets = [...]int{10, 20, 30}
)

type readingFocus struct {
	started   time.Time
	minutes   int
	displayed int
}

func (f readingFocus) active() bool {
	return !f.started.IsZero() && f.minutes > 0
}

func (f readingFocus) elapsedMinutes(now time.Time) int {
	return min(f.minutes, max(0, int(now.Sub(f.started)/time.Minute)))
}

func (r *reader) focusLabel() string {
	return r.pairingText("Foco", "Focus", "Concentración")
}

func (r *reader) focusFooter(now time.Time) string {
	elapsed := r.focus.elapsedMinutes(now)
	if elapsed == r.focus.minutes {
		return r.pairingText("Foco · Alvo atingido", "Focus · Goal reached", "Concentración · Meta lograda")
	}
	return fmt.Sprintf("%s · %d / %d min", r.focusLabel(), elapsed, r.focus.minutes)
}

func (r *reader) refreshFocusFooter(ctx context.Context, now time.Time) error {
	if r.focus.active() {
		elapsed := r.focus.elapsedMinutes(now)
		if elapsed == r.focus.displayed {
			return nil
		}
		r.focus.displayed = elapsed
	}
	return r.redrawArea(ctx, r.screenGeometry().status())
}

func (r *reader) focusCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.style
	paintSettingsHeader(canvas, style, r.focusLabel())
	paintSettingsText(canvas, style,
		r.pairingText("Escolha quanto tempo você quer ler nesta sessão.",
			"Choose how long you want to read in this session.",
			"Elige cuánto tiempo quieres leer en esta sesión."),
		margin, 250, right-margin)
	for index, minutes := range focusTargets {
		label := fmt.Sprintf("%d min", minutes)
		value := ""
		if r.focus.active() && r.focus.minutes == minutes {
			value = r.focusFooter(time.Now())
		}
		paintSettingsEntry(canvas, style, settingsRow(index+1), label, value, iconReading, pressed)
	}
	if r.focus.active() {
		stop := r.pairingText("Encerrar foco", "End focus", "Terminar concentración")
		paintSettingsEntry(canvas, style, settingsRow(4), stop, "", iconClose, pressed)
	}
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
	return canvas
}

func (r *reader) touchFocus(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		r.settings = settingsClosed
		return r.show(ctx, true)
	}
	for index, minutes := range focusTargets {
		if !point.In(settingsRow(index + 1)) {
			continue
		}
		now := time.Now()
		r.trackReadingSession(now)
		r.focus = readingFocus{started: now, minutes: minutes}
		r.settings = settingsClosed
		return r.show(ctx, true)
	}
	if r.focus.active() && point.In(settingsRow(4)) {
		r.focus = readingFocus{}
		r.settings = settingsClosed
		return r.show(ctx, true)
	}
	return nil
}
