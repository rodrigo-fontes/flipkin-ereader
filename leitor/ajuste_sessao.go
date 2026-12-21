package main

import (
	"context"
	"image"
	"slices"
	"strconv"
	"time"
)

var sessionIdleChoices = [...]int{3, defaultSessionIdleMinutes, 10, 15}

func (p deviceOptions) sessionIdleMinutes() int {
	if slices.Contains(sessionIdleChoices[:], p.SessionIdleMin) {
		return p.SessionIdleMin
	}
	return defaultSessionIdleMinutes
}

func (p deviceOptions) sessionIdleLimit() time.Duration {
	return time.Duration(p.sessionIdleMinutes()) * time.Minute
}

func (r *reader) sessionIdleTitle() string {
	return r.pairingText("Inatividade da sessão", "Session inactivity", "Inactividad de la sesión")
}

func (r *reader) paintSessionIdle(canvas *image.Gray, pressed image.Rectangle) {
	text := r.pairingText("A sessão termina após esse tempo sem virar a página.",
		"The session ends after this long without turning a page.",
		"La sesión termina tras este tiempo sin pasar de página.")
	paintSettingsText(canvas, r.style, text, margin, 272, right-margin)
	for i, minutes := range sessionIdleChoices {
		area := settingsRow(i + 1)
		shade := lightButtons.paint(canvas, area, buttonPressState(area == pressed))
		centeredText(canvas, r.style.action, area, strconv.Itoa(minutes)+" min", centeredBaseline(r.style.action, area), shade)
		if minutes == r.deviceOptions.sessionIdleMinutes() {
			y := area.Min.Y + (area.Dy()-56)/2
			paintControlIcon(canvas, image.Rect(right-88, y, right-32, y+56), iconCheck, shade)
		}
	}
	footer(canvas, r.style, r.labels.lighting.back, pressed == footerArea)
}

func (r *reader) touchSessionIdle(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		return r.selectSettings(ctx, settingsReading, footerArea)
	}
	for i, minutes := range sessionIdleChoices {
		area := settingsRow(i + 1)
		if !point.In(area) {
			continue
		}
		if err := r.confirmSetting(ctx, area); err != nil {
			return err
		}
		now := time.Now()
		r.expireReadingSession(now)
		prefs := r.deviceOptions
		prefs.SessionIdleMin = minutes
		if err := r.setDeviceOptions(prefs); err != nil {
			r.settingsNotice = r.labels.readingControls.failed
			return r.show(ctx, false)
		}
		r.expireReadingSession(now)
		return r.selectSettings(ctx, settingsReading, area)
	}
	return nil
}
