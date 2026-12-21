package main

import (
	"context"
	"image"
)

type restModeChoice struct {
	mode, title, detail string
}

func (r *reader) restModeTitle() string {
	return r.pairingText("Tela de descanso", "Sleep screen", "Pantalla de reposo")
}

func (r *reader) restModeChoices() [4]restModeChoice {
	word := r.pairingText
	return [4]restModeChoice{
		{restPet, word("Pet e leitura", "Pet and reading", "Mascota y lectura"),
			word("Mostra o pet quando disponível para esta leitura.", "Show your pet when available for this book.", "Muestra la mascota cuando está disponible para este libro.")},
		{restBook, word("Livro e estatísticas", "Book and statistics", "Libro y estadísticas"),
			word("Mostra a capa e seu progresso de leitura.", "Show the cover and your reading progress.", "Muestra la portada y tu progreso de lectura.")},
		{restCover, word("Somente capa", "Cover only", "Solo portada"),
			word("Mostra a capa do livro.", "Show the book cover.", "Muestra la portada del libro.")},
		{restDiscrete, word("Discreta", "Discreet", "Discreta"),
			word("Exibe a tela Em descanso.", "Show the Resting screen.", "Muestra la pantalla En reposo.")},
	}
}

func (r *reader) paintRestModes(canvas *image.Gray, pressed image.Rectangle) {
	style := r.style
	for i, choice := range r.restModeChoices() {
		area := settingsRow(i)
		shade := plainAction(canvas, area, area == pressed)
		indicator := image.Rect(area.Min.X+18, area.Min.Y+51, area.Min.X+58, area.Min.Y+91)
		rect(canvas, indicator, shade)
		fill := white
		if shade == white {
			fill = ink
		}
		rect(canvas, indicator.Inset(4), fill)
		if choice.mode == r.deviceOptions.restMode() {
			rect(canvas, indicator.Inset(10), shade)
		}
		x := area.Min.X + 84
		available := area.Max.X - x - 20
		write(canvas, style.ui, x, area.Min.Y+61, ellipsis(style.ui, choice.title, available), shade)
		write(canvas, style.settingsDetail, x, area.Min.Y+112, ellipsis(style.settingsDetail, choice.detail, available), shade)
		paintSettingsRowRule(canvas, area)
	}
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
}

func (r *reader) touchRestMode(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		return r.selectSettings(ctx, settingsReading, footerArea)
	}
	for i, choice := range r.restModeChoices() {
		area := settingsRow(i)
		if !point.In(area) {
			continue
		}
		if err := r.confirmSetting(ctx, area); err != nil {
			return err
		}
		options := r.deviceOptions
		options.RestMode, options.CoverSleep = choice.mode, false
		if err := r.setDeviceOptions(options); err != nil {
			r.settingsNotice = r.labels.readingControls.failed
		}
		return r.show(ctx, false)
	}
	return nil
}
