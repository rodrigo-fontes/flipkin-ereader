package main

import (
	"context"
	"image"
)

func deviceControlArea(index int) image.Rectangle {
	y := 230 + index*157
	return image.Rect(margin, y, right, y+140)
}

func (r *reader) deviceControlsCanvas(canvas *image.Gray, pressed image.Rectangle) {
	words := r.labels.readingControls
	p := r.deviceOptions
	for i, option := range []struct {
		label   string
		enabled bool
	}{
		{words.dark, p.Dark}, {words.pageRefresh, p.FullRefresh}, {words.reverse, p.ReverseButtons},
		{words.orientation, p.PortraitLock}, {words.clock, p.ShowClock}, {words.cover, p.CoverSleep},
	} {
		paintSettingsSwitch(canvas, r.style, deviceControlArea(i), option.label, option.enabled, true, pressed)
	}
	if r.reading {
		paintSettingsEntry(canvas, r.style, deviceControlArea(6), words.lockTouch, "", iconLight, pressed)
	}
	footer(canvas, r.style, r.labels.lighting.back, pressed == footerArea)
}

func (r *reader) touchDeviceControls(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		return r.selectSettings(ctx, settingsReady, footerArea)
	}
	p := r.deviceOptions
	values := []*bool{&p.Dark, &p.FullRefresh, &p.ReverseButtons, &p.PortraitLock, &p.ShowClock, &p.CoverSleep}
	for i, value := range values {
		area := deviceControlArea(i)
		if !point.In(area) {
			continue
		}
		if err := r.confirmButton(ctx, r.settingsCanvas(area)); err != nil {
			return err
		}
		*value = !*value
		r.settingsNotice = ""
		if err := r.setDeviceOptions(p); err != nil {
			r.settingsNotice = r.labels.readingControls.failed
		}
		return r.show(ctx, i == 0)
	}
	if r.reading && point.In(deviceControlArea(6)) {
		r.touchLocked = true
		r.settings = settingsClosed
		return r.show(ctx, false)
	}
	return nil
}

func (r *reader) displayFrame(frame *image.Gray) *image.Gray {
	if !r.deviceOptions.Dark {
		return frame
	}
	inverted := image.NewGray(frame.Bounds())
	for y := frame.Bounds().Min.Y; y < frame.Bounds().Max.Y; y++ {
		for x := frame.Bounds().Min.X; x < frame.Bounds().Max.X; x++ {
			inverted.Pix[inverted.PixOffset(x, y)] = 255 - frame.Pix[frame.PixOffset(x, y)]
		}
	}
	return inverted
}
