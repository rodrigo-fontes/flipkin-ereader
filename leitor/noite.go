package main

import (
	"context"
	"image"
	"time"
)

const nightLightLevel = 6

var quickNight = image.Rect(734, 40, 966, 160)

type nightPreferences struct {
	Dark  bool `json:"escuro"`
	Level int  `json:"luz"`
	Auto  int  `json:"auto"`
}

func (r *reader) currentNightPreferences(ctx context.Context) nightPreferences {
	current := nightPreferences{Dark: r.deviceOptions.Dark, Level: -1, Auto: -1}
	if d := r.lighting; d != nil && d.read != nil && d.write != nil {
		current.Level = d.readWithin(ctx, frontlightLevel, frontlightMax)
		current.Auto = d.readWithin(ctx, frontlightAuto, 1)
	}
	return current
}

func (r *reader) applyNightLighting(ctx context.Context, prefs nightPreferences) error {
	d := r.lighting
	if d == nil || d.write == nil {
		return nil
	}
	if prefs.Auto == 0 {
		if err := d.write(ctx, frontlightAuto, 0); err != nil {
			return err
		}
		d.auto = 0
	}
	if prefs.Level >= 0 {
		if err := d.write(ctx, frontlightLevel, prefs.Level); err != nil {
			return err
		}
		d.level = prefs.Level
	}
	if prefs.Auto == 1 {
		if err := d.write(ctx, frontlightAuto, 1); err != nil {
			return err
		}
		d.auto = 1
	}
	return nil
}

func (r *reader) toggleNight(ctx context.Context) error {
	r.cancelQuickProbe()
	if r.lightWrites.running != nil || len(r.lightWrites.pending) != 0 {
		return nil
	}
	if err := r.confirmSetting(ctx, quickNight); err != nil {
		return err
	}
	prefs := r.deviceOptions
	writeCtx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	current := r.currentNightPreferences(writeCtx)
	target := current
	if prefs.Night != nil {
		target = *prefs.Night
		prefs.Night = nil
	} else {
		prefs.Night = &current
		target.Dark = true
		if current.Auto == 1 && current.Level >= 0 {
			target.Auto = 0
		}
		if current.Level >= 0 {
			target.Level = min(current.Level, nightLightLevel)
		}
	}
	prefs.Dark = target.Dark
	r.settingsNotice = ""
	r.nightHint = false
	if r.applyNightLighting(writeCtx, target) != nil || r.setDeviceOptions(prefs) != nil {
		restore, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		_ = r.applyNightLighting(restore, current)
		r.settingsNotice = r.labels.lighting.failed
	}
	return r.show(ctx, true)
}

func (r *reader) suggestNight(now time.Time) {
	day := now.YearDay()
	r.nightHint = now.Hour() >= 21 && r.deviceOptions.Night == nil && r.nightHintDay != day
	if r.nightHint {
		r.nightHintDay = day
	}
}

func (r *reader) paintNightHint(canvas *image.Gray) {
	if !r.nightHint || r.deviceOptions.ShowClock || r.readingQuickHint {
		return
	}
	label := r.pairingText("Noite nos Controles rápidos", "Night in Quick controls", "Noche en Controles rápidos")
	face := r.style.settingsDetail
	write(canvas, face, right-measure(face, label), 76, label, muted)
}
