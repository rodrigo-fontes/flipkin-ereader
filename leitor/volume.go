package main

import (
	"context"
	"fmt"
	"image"
)

type deviceVolume struct {
	read  func(context.Context) (int, error)
	write func(context.Context, int) error
	level int
}

func (r *reader) refreshVolume(ctx context.Context) {
	if r.volume != nil {
		r.volume.refresh(ctx, r.airplane())
	}
}

func (v *deviceVolume) refresh(ctx context.Context, airplane bool) {
	v.level = -1
	if airplane {
		return
	}
	if value, err := v.read(ctx); err == nil && value >= 0 && value <= 100 {
		v.level = value
	}
}

var (
	quickVolume = image.Rect(margin, 614, right, 790)
	volumeDown  = image.Rect(margin, 703, margin+88, 783)
	volumeUp    = image.Rect(right-88, 703, right, 783)
)

func volumeTrack() image.Rectangle {
	return image.Rect(volumeDown.Max.X+36, quickVolume.Min.Y+91, volumeUp.Min.X-36, quickVolume.Max.Y-11)
}

func (r *reader) quickVolumeOffset() int {
	if r.volume != nil && r.volume.level >= 0 && !r.airplane() {
		return 188
	}
	return 0
}

var audioWords = map[string][3]string{
	"pt": {"Volume", "Fone Bluetooth", "Não foi possível ajustar o volume."},
	"en": {"Volume", "Bluetooth headphones", "Could not adjust volume."},
	"es": {"Volumen", "Auriculares Bluetooth", "No se pudo ajustar el volumen."},
}

func (r *reader) paintQuickVolume(canvas *image.Gray, pressed image.Rectangle) {
	labels := r.labels.audio
	write(canvas, r.style.ui, margin, quickVolume.Min.Y+39, labels[0], ink)
	write(canvas, r.style.settingsDetail, margin, quickVolume.Min.Y+76, labels[1], muted)
	value := r.volume.level
	label := fmt.Sprintf("%d%%", value)
	write(canvas, r.style.ui, right-measure(r.style.ui, label), quickVolume.Min.Y+39, label, ink)
	centeredButton(canvas, r.style.action, volumeDown, "−", pressed == volumeDown)
	centeredButton(canvas, r.style.action, volumeUp, "+", pressed == volumeUp)
	track := volumeTrack()
	x := track.Min.X + (track.Dx()-1)*value/100
	y := track.Min.Y + track.Dy()/2
	rect(canvas, image.Rect(track.Min.X, y-3, track.Max.X, y+3), rule)
	rect(canvas, image.Rect(track.Min.X, y-3, x, y+3), ink)
	rect(canvas, image.Rect(x-12, y-21, x+12, y+21), ink)
}

func (r *reader) touchVolume(ctx context.Context, point image.Point) error {
	if r.quickVolumeOffset() == 0 {
		return nil
	}
	track := volumeTrack()
	value := min(max(0, (100*(point.X-track.Min.X)+(track.Dx()-1)/2)/(track.Dx()-1)), 100)
	var button image.Rectangle
	switch {
	case point.In(volumeDown):
		button = volumeDown
		value = max(0, r.volume.level-5)
	case point.In(volumeUp):
		button = volumeUp
		value = min(100, r.volume.level+5)
	}
	r.settingsNotice = ""
	if value != r.volume.level {
		if !button.Empty() {
			if err := r.confirmSetting(ctx, button); err != nil {
				return err
			}
		}
		err := r.volume.write(ctx, value)
		r.refreshVolume(ctx)
		if err != nil || r.volume.level != value {
			r.settingsNotice = r.labels.audio[2]
		}
	}
	return r.show(ctx, false)
}
