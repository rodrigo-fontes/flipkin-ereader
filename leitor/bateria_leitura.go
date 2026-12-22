package main

import (
	"fmt"
	"image"
	"image/color"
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
	const glyphWidth = 50
	face := r.style.settingsDetail
	area := readerBatteryArea
	center := image.Pt(area.Min.X+glyphWidth/2, (area.Min.Y+area.Max.Y)/2)
	paintBatteryGlyph(canvas, center, glyphWidth, level, ink)
	write(canvas, face, area.Min.X+glyphWidth+12, centeredBaseline(face, area), label, ink)
}

func paintBatteryGlyph(canvas *image.Gray, center image.Point, width, level int, shade color.Gray) {
	height := width * 9 / 20
	capWidth, gap := max(3, width/10), 2
	strength := max(2, width/18)
	left, top := center.X-width/2, center.Y-height/2
	body := image.Rect(left, top, left+width-capWidth-gap, top+height)
	background := canvas.GrayAt(center.X, center.Y)
	radius := height / 4
	roundedAction(canvas, body, radius, shade)
	roundedAction(canvas, body.Inset(strength), radius-strength, background)

	capHeight := height * 2 / 5
	terminal := image.Rect(body.Max.X+gap, center.Y-capHeight/2, left+width, center.Y-capHeight/2+capHeight)
	roundedAction(canvas, terminal, capWidth/2, shade)

	if level > 0 {
		charge := body.Inset(strength + 2)
		charge.Max.X = charge.Min.X + max(1, (charge.Dx()*min(level, 100)+50)/100)
		roundedAction(canvas, charge, min(3, charge.Dx()/2), shade)
	}
}
