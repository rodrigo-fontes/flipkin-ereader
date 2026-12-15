package main

import (
	"context"
	"fmt"
	"image"
	"log"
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
	lightAuto      = image.Rect(margin, 572, right, 714)
)

func lightControls(area image.Rectangle) (decrease, increase, track image.Rectangle) {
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
	write(canvas, style.ui, area.Min.X+24, area.Min.Y+66, labels.intensity, ink)
	level := labels.unavailable
	if r.lighting != nil && r.lighting.level >= 0 {
		level = fmt.Sprintf("%d / %d", r.lighting.level, frontlightMax)
	}
	write(canvas, style.ui, area.Max.X-24-measure(style.ui, level), area.Min.Y+66, level, ink)
	if r.lighting == nil || r.lighting.level < 0 {
		return
	}
	decrease, increase, track := lightControls(area)
	baseline := decrease.Min.Y + decrease.Dy()/2 + 16
	centeredButton(canvas, style.action, decrease, "−", baseline, pressed == decrease)
	centeredButton(canvas, style.action, increase, "+", baseline, pressed == increase)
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
	paintSettingsSwitch(canvas, style, lightAuto, labels.auto, auto, available, pressed)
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
	if (property == frontlightLevel && d.level == value) || (property == frontlightAuto && d.auto == value) {
		return nil
	}
	r.cancelQuickProbe()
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
