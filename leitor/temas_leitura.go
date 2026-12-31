package main

import (
	"context"
	"image"
)

type typographyProfile struct {
	name, detail string
	options      readingOptions
}

func (r *reader) typographyProfiles() [3]typographyProfile {
	text := r.pairingText
	return [3]typographyProfile{
		{text("Clássico", "Classic", "Clásico"), text("Charis SIL · texto justificado", "Charis SIL · justified", "Charis SIL · texto justificado"), defaultReaderProfile},
		{text("Texto maior", "Large text", "Texto grande"), "Atkinson Hyperlegible Next", readingOptions{Family: 5, Size: 66, Intensity: 1, Spacing: 2, Margins: 1}},
		{text("Espaçado", "Open spacing", "Espaciado"), "OpenDyslexic", readingOptions{Family: 7, Size: 53, Spacing: 2, Margins: 1, WordSpacing: 2, NoHyphenation: true}},
	}
}

func (r *reader) typographyProfilesCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.listTypography()
	paintSettingsHeader(canvas, style, r.pairingText("Temas de leitura", "Reading themes", "Temas de lectura"))
	for i, profile := range r.typographyProfiles() {
		paintSettingsEntry(canvas, style, r.chapterListRow(i), profile.name, profile.detail, iconReading, pressed)
	}
	footer(canvas, style, r.labels.cancel, pressed == footerArea)
	return canvas
}

func (r *reader) touchTypographyProfiles(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		r.settings = settingsTypography
		return r.show(ctx, false)
	}
	for i, profile := range r.typographyProfiles() {
		if point.In(r.chapterListRow(i)) {
			r.settings = settingsTypography
			profile.options.Landscape = r.typographyOptions().Landscape
			return r.changeReadingOptions(ctx, profile.options)
		}
	}
	return nil
}
