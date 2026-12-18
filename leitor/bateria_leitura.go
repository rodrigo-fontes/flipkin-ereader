package main

import (
	"fmt"
	"image"
)

const lowBatteryPercent = 15

var (
	readingBatteryArea = image.Rect(margin, 40, 490, 88)
	homeBatteryArea    = image.Rect(820, 190, right, 242)
)

func (r *reader) paintReaderBattery(canvas *image.Gray, area image.Rectangle) {
	level := r.deviceBattery
	if r.batteryLevel == nil || level < 0 || level > 100 {
		return
	}
	label := fmt.Sprintf("%d%%", level)
	if level <= lowBatteryPercent {
		label = fmt.Sprintf(r.pairingText("Bateria fraca · %d%%", "Low battery · %d%%", "Batería baja · %d%%"), level)
	}
	face := r.style.settingsDetail
	x := area.Min.X
	if area == homeBatteryArea {
		x = area.Max.X - 42 - measure(face, label)
	}
	top := area.Min.Y + (area.Dy()-32)/2
	paintControlIcon(canvas, image.Rect(x, top, x+32, top+32), iconBattery, ink)
	write(canvas, face, x+42, centeredBaseline(face, area), label, ink)
}
