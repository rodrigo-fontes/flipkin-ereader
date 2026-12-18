package main

import (
	"context"
	"image"
)

func deviceControlArea(index int) image.Rectangle {
	return settingsRow(index)
}

func (r *reader) deviceControlsCanvas(canvas *image.Gray, pressed image.Rectangle) {
	words := r.labels.readingControls
	p := r.deviceOptions
	for i, option := range []struct {
		label   string
		enabled bool
		icon    settingsIcon
	}{
		{words.dark, p.Dark, iconDark}, {words.clearScreen, false, iconSync}, {words.reverse, p.ReverseButtons, iconReading},
		{words.orientation, p.PortraitLock, iconOrientation}, {words.clock, p.ShowClock, iconClock}, {words.cover, p.CoverSleep, iconCover},
	} {
		if i == 1 {
			paintSettingsEntry(canvas, r.style, deviceControlArea(i), option.label, "", option.icon, pressed)
			continue
		}
		paintSettingsSwitch(canvas, r.style, deviceControlArea(i), option.label, option.icon, option.enabled, true, pressed)
	}
	if r.reading {
		paintSettingsEntry(canvas, r.style, deviceControlArea(6), words.lockTouch, "", iconTouchLock, pressed)
	}
	footer(canvas, r.style, r.labels.lighting.back, pressed == footerArea)
}

func (r *reader) touchDeviceControls(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		return r.selectSettings(ctx, settingsReady, footerArea)
	}
	clean := deviceControlArea(1)
	if point.In(clean) {
		if err := r.confirmSetting(ctx, clean); err != nil {
			return err
		}
		return r.show(ctx, true)
	}
	p := r.deviceOptions
	values := []*bool{&p.Dark, nil, &p.ReverseButtons, &p.PortraitLock, &p.ShowClock, &p.CoverSleep}
	for i, value := range values {
		area := deviceControlArea(i)
		if value == nil || !point.In(area) {
			continue
		}
		if err := r.confirmSetting(ctx, area); err != nil {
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
	if !r.deviceOptions.Dark || r.settings == settingsRestarting {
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
