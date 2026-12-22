package main

import (
	"context"
	"fmt"
	"image"
	"log"
	"time"
)

const frontlightMax = 24

type lightProperty string

const (
	frontlightLevel lightProperty = "flIntensity"
	frontlightAuto  lightProperty = "flAuto"
)

type deviceLighting struct {
	read  func(context.Context, lightProperty) (int, error)
	write func(context.Context, lightProperty, int) error
	level int
	auto  int
}

func (d *deviceLighting) refresh(ctx context.Context) {
	d.level = d.readWithin(ctx, frontlightLevel, frontlightMax)
	d.auto = d.readWithin(ctx, frontlightAuto, 1)
}

func (d *deviceLighting) readWithin(ctx context.Context, property lightProperty, upper int) int {
	value, err := d.read(ctx, property)
	if err != nil || value < 0 || value > upper {
		return -1
	}
	return value
}

type lightingWords struct {
	title, intensity, auto, enabled, disabled, unavailable, failed, back string
}

var (
	lightLevelArea = image.Rect(margin, 255, right, 493)
	lightAuto      = settingsRow(2)
)

func lightControls(area image.Rectangle) (decrease, increase, track image.Rectangle) {
	if area == quickLight {
		return image.Rect(80, 276, 200, 396), image.Rect(632, 276, 752, 396), image.Rect(232, 276, 600, 396)
	}
	decrease = image.Rect(area.Min.X+20, area.Min.Y+104, area.Min.X+130, area.Max.Y-18)
	increase = image.Rect(area.Max.X-130, area.Min.Y+104, area.Max.X-20, area.Max.Y-18)
	track = image.Rect(decrease.Max.X+34, decrease.Min.Y, increase.Min.X-34, decrease.Max.Y)
	return
}

var lightDecrease, lightIncrease, _ = lightControls(lightLevelArea)

func (r *reader) paintLightLevel(canvas *image.Gray, area, pressed image.Rectangle) {
	style, labels := r.style, r.labels.lighting
	rect(canvas, area, rule)
	rect(canvas, area.Inset(3), white)
	baseline := area.Min.Y + 66
	if area == quickLight {
		baseline = 256
	}
	write(canvas, style.ui, area.Min.X+24, baseline, labels.intensity, ink)
	level := labels.unavailable
	if r.lighting != nil && r.lighting.level >= 0 {
		level = fmt.Sprintf("%d / %d", r.lighting.level, frontlightMax)
	}
	write(canvas, style.ui, area.Max.X-24-measure(style.ui, level), baseline, level, ink)
	if r.lighting == nil || r.lighting.level < 0 {
		return
	}
	decrease, increase, track := lightControls(area)
	down, up := buttonPressState(pressed == decrease), buttonPressState(pressed == increase)
	if r.lighting.level == 0 {
		down = buttonDisabled
	}
	if r.lighting.level == frontlightMax {
		up = buttonDisabled
	}
	centeredButtonState(canvas, style.action, decrease, "−", down)
	centeredButtonState(canvas, style.action, increase, "+", up)
	center := track.Min.Y + track.Dy()/2
	position := track.Min.X + track.Dx()*r.lighting.level/frontlightMax
	rect(canvas, image.Rect(track.Min.X, center-5, track.Max.X, center+6), rule)
	rect(canvas, image.Rect(track.Min.X, center-5, position, center+6), ink)
	thumb := image.Rect(position-16, center-26, position+16, center+26)
	rect(canvas, thumb, ink)
	rect(canvas, thumb.Inset(5), white)
	rect(canvas, thumb.Inset(10), ink)
}

func (r *reader) paintLighting(canvas *image.Gray, pressed image.Rectangle) {
	labels, style := r.labels.lighting, r.style
	r.paintLightLevel(canvas, lightLevelArea, pressed)
	available := r.lighting != nil && r.lighting.auto >= 0
	auto := available && r.lighting.auto == 1
	paintSettingsSwitch(canvas, style, lightAuto, labels.auto, iconLight, auto, available, pressed)
	if auto {
		paintSettingsText(canvas, style, r.labels.controls.autoLightHint, margin, 784, right-margin)
	}
	footer(canvas, style, labels.back, pressed == footerArea)
}

func (r *reader) touchLighting(ctx context.Context, point image.Point) error {
	switch {
	case point.In(footerArea):
		return r.selectSettings(ctx, settingsReady, footerArea)
	case point.In(lightAuto):
		return r.changeAutoLight(ctx, lightAuto)
	case point.In(lightLevelArea):
		return r.touchLightLevel(ctx, lightLevelArea, point)
	}
	return nil
}

func sliderValue(track image.Rectangle, x int) int {
	offset := min(max(x-track.Min.X, 0), track.Dx())
	return (offset*frontlightMax + track.Dx()/2) / track.Dx()
}

func (r *reader) touchLightLevel(ctx context.Context, area image.Rectangle, point image.Point) error {
	d := r.lighting
	if d == nil || d.level < 0 {
		return nil
	}
	decrease, increase, track := lightControls(area)
	switch {
	case point.In(decrease):
		return r.changeLighting(ctx, decrease, frontlightLevel, max(0, d.level-1))
	case point.In(increase):
		return r.changeLighting(ctx, increase, frontlightLevel, min(frontlightMax, d.level+1))
	case point.In(track):
		return r.changeLighting(ctx, image.Rectangle{}, frontlightLevel, sliderValue(track, point.X))
	}
	return nil
}

func (r *reader) changeAutoLight(ctx context.Context, pressed image.Rectangle) error {
	if r.lighting == nil || r.lighting.auto < 0 {
		return nil
	}
	return r.changeLighting(ctx, pressed, frontlightAuto, 1-r.lighting.auto)
}

func (r *reader) changeLighting(ctx context.Context, area image.Rectangle, property lightProperty, value int) error {
	d := r.lighting
	if r.nightWork != nil {
		return nil
	}
	if (property == frontlightLevel && d.level == value) || (property == frontlightAuto && d.auto == value) {
		return nil
	}
	r.cancelQuickProbe()
	if _, native := r.panel.(regionDisplay); native {
		return r.queueLightUpdate(ctx, property, value)
	}
	if !area.Empty() {
		if err := r.confirmSetting(ctx, area); err != nil {
			return err
		}
	}
	r.settingsNotice = ""
	err := d.write(ctx, property, value)
	d.refresh(ctx)
	if err != nil || property == frontlightAuto && d.auto != value || property == frontlightLevel && d.level != value {
		log.Printf("ajustar iluminação (%s) para %d: nível %d, automático %d, erro %v", property, value, d.level, d.auto, err)
		r.settingsNotice = r.labels.lighting.failed
	} else if property == frontlightLevel && d.auto == 1 && r.settings == settingsQuick {
		r.settingsNotice = r.labels.controls.autoLightHint
	}
	return r.show(ctx, false)
}

type lightUpdates struct {
	pending map[lightProperty]int
	delay   <-chan time.Time
	timer   *time.Timer
	running <-chan lightUpdateResult
	cancel  context.CancelFunc
}

type lightUpdateResult struct {
	state  deviceLighting
	failed bool
}

func (d *deviceLighting) cache(property lightProperty, value int) {
	if property == frontlightLevel {
		d.level = value
	} else {
		d.auto = value
	}
}

func (r *reader) queueLightUpdate(ctx context.Context, property lightProperty, value int) error {
	work := &r.lightWrites
	if work.pending == nil {
		work.pending = make(map[lightProperty]int)
	}
	work.pending[property] = value
	r.lighting.cache(property, value)
	if work.timer != nil {
		work.timer.Stop()
	}
	work.timer = time.NewTimer(140 * time.Millisecond)
	work.delay = work.timer.C
	r.settingsNotice = ""
	return r.redrawLight(ctx)
}

func (r *reader) startLightUpdate(parent context.Context) {
	work := &r.lightWrites
	work.delay = nil
	if work.running != nil || len(work.pending) == 0 {
		return
	}
	pending := work.pending
	work.pending = nil
	state := *r.lighting
	ctx, cancel := context.WithCancel(parent)
	complete := make(chan lightUpdateResult, 1)
	work.running, work.cancel = complete, cancel
	go func() {
		failed := false
		for _, property := range []lightProperty{frontlightAuto, frontlightLevel} {
			if value, ok := pending[property]; ok && ctx.Err() == nil {
				if err := state.write(ctx, property, value); err != nil {
					failed = true
				}
			}
		}
		state.refresh(ctx)
		for property, value := range pending {
			if property == frontlightAuto && state.auto != value || property == frontlightLevel && state.level != value {
				failed = true
			}
		}
		complete <- lightUpdateResult{state, failed}
	}()
}

func (r *reader) endLightUpdate(ctx context.Context, result lightUpdateResult, redraw bool) error {
	work := &r.lightWrites
	work.cancel()
	work.running, work.cancel = nil, nil
	r.lighting = &result.state
	for property, value := range work.pending {
		r.lighting.cache(property, value)
	}
	if len(work.pending) > 0 && work.delay == nil {
		r.startLightUpdate(ctx)
	}
	if !redraw || r.settings != settingsLighting && r.settings != settingsQuick {
		return nil
	}
	r.settingsNotice = ""
	if result.failed && work.running == nil && len(work.pending) == 0 {
		r.settingsNotice = r.labels.lighting.failed
	}
	if !result.failed && r.lighting.auto == 1 && r.settings == settingsQuick {
		r.settingsNotice = r.labels.controls.autoLightHint
	}
	return r.redrawLight(ctx)
}

func (r *reader) redrawLight(ctx context.Context) error {
	if r.settings == settingsQuick {
		panel, _, _, _ := r.quickActions()
		return r.redrawArea(ctx, image.Rect(margin, quickLight.Min.Y, right, panel.Max.Y-7))
	}
	return r.redrawArea(ctx, image.Rect(margin, lightLevelArea.Min.Y, right, 900))
}
