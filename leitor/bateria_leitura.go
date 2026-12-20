package main

import (
	"fmt"
	"image"
)

const lowBatteryPercent = 15

var readerBatteryArea = image.Rect(margin, 16, 490, 64)

func (r *reader) paintReaderBattery(canvas *image.Gray) {
	level := r.deviceBattery
	if r.batteryLevel == nil || level < 0 || level > 100 {
		return
	}
	label := fmt.Sprintf("%d%%", level)
	if level <= lowBatteryPercent {
		label = fmt.Sprintf(r.pairingText("Bateria fraca · %d%%", "Low battery · %d%%", "Batería baja · %d%%"), level)
	}
	face := r.style.settingsDetail
	area := readerBatteryArea
	x := area.Min.X
	top := area.Min.Y + (area.Dy()-32)/2
	paintControlIcon(canvas, image.Rect(x, top, x+32, top+32), iconBattery, ink)
	write(canvas, face, x+42, centeredBaseline(face, area), label, ink)
}
