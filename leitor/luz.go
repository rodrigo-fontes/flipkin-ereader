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
	lightDecrease = image.Rect(margin, 365, margin+164, 487)
	lightIncrease = image.Rect(right-164, 365, right, 487)
	lightAuto     = image.Rect(margin, 579, right, 701)
)

func (r *reader) paintLighting(canvas *image.Gray, pressed image.Rectangle) {
	labels, style := r.labels.lighting, r.style
	level := labels.unavailable
	if r.lighting.level >= 0 {
		level = fmt.Sprintf("%d / %d", r.lighting.level, frontlightMax)
	}
	write(canvas, style.shelfHeading, margin, 314, labels.intensity, ink)
	write(canvas, style.action, (margin+right-measure(style.action, level))/2, 442, level, ink)
	if r.lighting.level > 0 {
		centeredButton(canvas, style.action, lightDecrease, "−", 442, pressed == lightDecrease)
	}
	if r.lighting.level >= 0 && r.lighting.level < frontlightMax {
		centeredButton(canvas, style.action, lightIncrease, "+", 442, pressed == lightIncrease)
	}
	state := labels.unavailable
	switch r.lighting.auto {
	case 0:
		state = labels.disabled
	case 1:
		state = labels.enabled
	}
	shade := ink
	if r.lighting.auto >= 0 {
		shade = plainAction(canvas, lightAuto, pressed == lightAuto)
	}
	write(canvas, style.detail, lightAuto.Min.X+28, lightAuto.Min.Y+77, labels.auto, shade)
	write(canvas, style.detail, lightAuto.Max.X-28-measure(style.detail, state), lightAuto.Min.Y+77, state, shade)
	footer(canvas, style, labels.back, pressed == footerArea)
}

func (r *reader) touchLighting(ctx context.Context, point image.Point) error {
	d := r.lighting
	var area image.Rectangle
	var property lightProperty
	var value int
	switch {
	case point.In(footerArea):
		r.settings = settingsReady
		r.settingsNotice = ""
		return r.show(ctx, false)
	case point.In(lightDecrease) && d.level > 0:
		area, property, value = lightDecrease, frontlightLevel, d.level-1
	case point.In(lightIncrease) && d.level >= 0 && d.level < frontlightMax:
		area, property, value = lightIncrease, frontlightLevel, d.level+1
	case point.In(lightAuto) && d.auto >= 0:
		area, property, value = lightAuto, frontlightAuto, 1-d.auto
	default:
		return nil
	}
	if err := r.confirmButton(ctx, r.settingsCanvas(area)); err != nil {
		return err
	}
	r.settingsNotice = ""
	err := d.write(ctx, property, value)
	d.refresh(ctx)
	if err != nil || property == frontlightAuto && d.auto != value || property == frontlightLevel && d.level != value {
		log.Printf("ajustar iluminação (%s) para %d: nível %d, automático %d, erro %v", property, value, d.level, d.auto, err)
		r.settingsNotice = r.labels.lighting.failed
	}
	return r.show(ctx, false)
}
