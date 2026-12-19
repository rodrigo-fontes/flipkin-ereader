package main

import (
	"context"
	"image"
	"strconv"
)

func deviceControlArea(index int) image.Rectangle {
	top := 220 + index*139
	return image.Rect(margin, top, right, top+130)
}

func (r *reader) listTypography() *typography {
	if !r.deviceOptions.LargeInterface {
		return r.style
	}
	style := *r.style
	style.ui, style.settingsDetail = style.action, style.detail
	return &style
}

func (r *reader) largeInterfaceLabel() string {
	return r.pairingText("Interface maior", "Larger interface", "Interfaz más grande")
}

func (r *reader) deviceControlsCanvas(canvas *image.Gray, pressed image.Rectangle) {
	style := r.listTypography()
	words := r.labels.readingControls
	p := r.deviceOptions
	for i, option := range []struct {
		label   string
		enabled bool
		icon    settingsIcon
	}{
		{words.dark, p.Dark, iconDark}, {words.clearScreen, false, iconSync}, {words.reverse, p.ReverseButtons, iconReading},
		{words.orientation, p.PortraitLock, iconOrientation}, {words.clock, p.ShowClock, iconClock}, {r.pairingText("Tela de descanso", "Sleep screen", "Pantalla de reposo"), false, iconCover},
	} {
		if i == 5 {
			label := option.label + " · " + r.restModeLabel()
			paintSettingsEntry(canvas, style, deviceControlArea(i), label, "", option.icon, pressed)
			continue
		}
		if i == 1 {
			paintSettingsEntry(canvas, style, deviceControlArea(i), option.label, "", option.icon, pressed)
			continue
		}
		paintSettingsSwitch(canvas, style, deviceControlArea(i), option.label, option.icon, option.enabled, true, pressed)
	}
	minutes := strconv.Itoa(r.deviceOptions.sessionIdleMinutes()) + " min"
	paintSettingsEntry(canvas, style, deviceControlArea(6), r.sessionIdleTitle()+" · "+minutes, "", iconClock, pressed)
	paintSettingsSwitch(canvas, style, deviceControlArea(7), r.largeInterfaceLabel(), iconSettings, p.LargeInterface, true, pressed)
	if r.reading {
		paintSettingsEntry(canvas, style, deviceControlArea(8), words.lockTouch, "", iconTouchLock, pressed)
	}
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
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
	if area := deviceControlArea(5); point.In(area) {
		if err := r.confirmSetting(ctx, area); err != nil {
			return err
		}
		p := r.deviceOptions
		previous := p.restMode()
		p.CoverSleep = false
		switch previous {
		case restCover:
			p.RestMode = restDiscrete
		case restDiscrete:
			p.RestMode = restPet
		default:
			p.RestMode = restCover
		}
		if err := r.setDeviceOptions(p); err != nil {
			r.settingsNotice = r.labels.readingControls.failed
		}
		return r.show(ctx, false)
	}
	p := r.deviceOptions
	values := []*bool{&p.Dark, nil, &p.ReverseButtons, &p.PortraitLock, &p.ShowClock}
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
	if area := deviceControlArea(6); point.In(area) {
		if err := r.confirmSetting(ctx, area); err != nil {
			return err
		}
		return r.selectSettings(ctx, settingsSessionIdle, area)
	}
	if area := deviceControlArea(7); point.In(area) {
		if err := r.confirmSetting(ctx, area); err != nil {
			return err
		}
		p.LargeInterface = !p.LargeInterface
		r.settingsNotice = ""
		if err := r.setDeviceOptions(p); err != nil {
			r.settingsNotice = r.labels.readingControls.failed
		}
		return r.show(ctx, true)
	}
	if r.reading && point.In(deviceControlArea(8)) {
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

const (
	restPet      = "pet"
	restCover    = "capa"
	restDiscrete = "discreta"
)

func (p deviceOptions) restMode() string {
	switch p.RestMode {
	case restPet, restCover, restDiscrete:
		return p.RestMode
	}
	if p.CoverSleep {
		return restCover
	}
	return restPet
}

func (r *reader) restModeLabel() string {
	switch r.deviceOptions.restMode() {
	case restCover:
		return r.pairingText("Capa", "Cover", "Portada")
	case restDiscrete:
		return r.pairingText("Discreta", "Discreet", "Discreta")
	default:
		return "Pet"
	}
}
