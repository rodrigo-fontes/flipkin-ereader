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

func (d *deviceLighting) currentNightPreferences(ctx context.Context, dark bool) nightPreferences {
	current := nightPreferences{Dark: dark, Level: -1, Auto: -1}
	if d != nil && d.read != nil && d.write != nil {
		current.Level = d.readWithin(ctx, frontlightLevel, frontlightMax)
		current.Auto = d.readWithin(ctx, frontlightAuto, 1)
	}
	return current
}

func (d *deviceLighting) applyNightLighting(ctx context.Context, prefs nightPreferences) error {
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

type nightResult struct {
	light    *deviceLighting
	previous nightPreferences
	target   nightPreferences
	saved    *nightPreferences
	err      error
}

func (r *reader) toggleNight(ctx context.Context) error {
	if r.nightWork != nil || r.lightWrites.running != nil || len(r.lightWrites.pending) != 0 {
		return nil
	}
	r.cancelQuickProbe()
	r.settingsNotice, r.nightHint = "", false
	prefs := r.deviceOptions
	var light *deviceLighting
	if r.lighting != nil {
		copy := *r.lighting
		light = &copy
	}
	work := func() nightResult {
		writeCtx, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		previous := light.currentNightPreferences(writeCtx, prefs.Dark)
		result := nightResult{light: light, previous: previous, target: previous}
		if prefs.Night != nil {
			result.target = *prefs.Night
		} else {
			result.saved = &previous
			result.target.Dark = true
			if previous.Level >= 0 {
				result.target.Level = min(previous.Level, nightLightLevel)
				if previous.Auto == 1 {
					result.target.Auto = 0
				}
			}
		}
		result.err = light.applyNightLighting(writeCtx, result.target)
		if result.err != nil {
			restoreCtx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			_ = light.applyNightLighting(restoreCtx, previous)
		}
		return result
	}
	if _, native := r.panel.(regionDisplay); !native {
		return r.finishNightLighting(ctx, work(), true)
	}
	results := make(chan nightResult, 1)
	r.nightWork = results
	if err := r.redrawArea(ctx, quickNight); err != nil {
		r.nightWork = nil
		return err
	}
	go func() { results <- work() }()
	return nil
}

func (r *reader) finishNightLighting(ctx context.Context, result nightResult, redraw bool) error {
	r.nightWork = nil
	if result.err == nil {
		prefs := r.deviceOptions
		prefs.Dark, prefs.Night = result.target.Dark, result.saved
		result.err = r.setDeviceOptions(prefs)
		if result.err != nil {
			restoreCtx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			_ = result.light.applyNightLighting(restoreCtx, result.previous)
		}
	}
	if r.lighting != nil && result.light != nil {
		r.lighting.level, r.lighting.auto = result.light.level, result.light.auto
	}
	if result.err != nil {
		r.settingsNotice = r.labels.lighting.failed
	}
	if redraw {
		return r.show(ctx, true)
	}
	return nil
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
	write(canvas, face, canvas.Bounds().Max.X-margin-measure(face, label), 76, label, muted)
}
