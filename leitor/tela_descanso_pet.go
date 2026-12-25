package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	resize "golang.org/x/image/draw"
	"golang.org/x/image/font"
)

type petRestLabels struct {
	rest, reading, progress, hours, days, health, sync, pending string
	states                                                      map[string]string
}

var petRestTranslations = map[string]petRestLabels{
	"pt": {"Em descanso", "Leitura atual", "Progresso geral", "Horas", "Dias", "Saúde", "Atualizado em %s", "Horas, dias e saúde aparecem depois da próxima sincronização.",
		map[string]string{"bem": "Bem", "ovo": "Ovo", "fome": "Com fome", "doente": "Baixa", "hiberna": "Hibernando"}},
	"en": {"Resting", "Current reading", "Overall progress", "Hours", "Days", "Health", "Updated %s", "Hours, days and health will appear after the next sync.",
		map[string]string{"bem": "Well", "ovo": "Egg", "fome": "Hungry", "doente": "Low", "hiberna": "Hibernating"}},
	"es": {"En reposo", "Lectura actual", "Progreso general", "Horas", "Días", "Salud", "Actualizado el %s", "Las horas, los días y la salud aparecerán tras la próxima sincronización.",
		map[string]string{"bem": "Bien", "ovo": "Huevo", "fome": "Con hambre", "doente": "Baja", "hiberna": "Hibernando"}},
}

func petRestPanel(canvas *image.Gray, area image.Rectangle) {
	// Os cantos em degrau seguem a referência aprovada.
	box := func(bounds image.Rectangle, shade color.Gray) {
		rect(canvas, image.Rect(bounds.Min.X+8, bounds.Min.Y, bounds.Max.X-8, bounds.Max.Y), shade)
		rect(canvas, image.Rect(bounds.Min.X, bounds.Min.Y+8, bounds.Max.X, bounds.Max.Y-8), shade)
	}
	box(area.Add(image.Pt(12, 12)), ink)
	box(area, ink)
	box(area.Inset(6), white)
}

func petRestArt(art *image.Gray) image.Rectangle {
	// O formato 1 reserva as linhas 250 a 1169 para a arte em 2×.
	sprite := art.Bounds().Intersect(image.Rect(0, 250, width, 1170))
	minX, minY, maxX, maxY := sprite.Max.X, sprite.Max.Y, 0, 0
	for y := sprite.Min.Y; y < sprite.Max.Y; y++ {
		for x := sprite.Min.X; x < sprite.Max.X; x++ {
			if art.GrayAt(x, y).Y < 250 {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x+1), max(maxY, y+1)
			}
		}
	}
	if maxX <= minX || maxY <= minY {
		return image.Rectangle{}
	}
	return image.Rect(minX, minY, maxX, maxY)
}

func (r *reader) paintPetRest(art *image.Gray, data *petPresentation, key string, reading bool) *image.Gray {
	source := petRestArt(art)
	if source.Empty() {
		return art
	}
	canvas, style := blank(), r.style
	labels, ok := petRestTranslations[r.language]
	if !ok {
		labels = petRestTranslations["pt"]
	}
	center := func(face font.Face, y int, text string, shade color.Gray) {
		text = ellipsis(face, text, width-2*margin)
		write(canvas, face, (width-measure(face, text))/2, y, text, shade)
	}
	paintMarkAt(canvas, style, image.Pt(width/2, 133), 448)
	bubble := image.Rect(64, 228, width-76, 378)
	petRestPanel(canvas, bubble)
	rect(canvas, image.Rect(280, 378, 316, 390), ink)
	rect(canvas, image.Rect(286, 372, 310, 384), white)
	status := labels.rest
	if reading {
		status = labels.reading
	}
	center(style.shelfHeading, 322, status, ink)

	// O recorte do sprite já retirou as margens transparentes da arte.
	area := image.Rect(232, 396, width-232, 1009)
	if reading {
		area = image.Rect(232, 462, width-232, 998)
	}
	paintRestSprite(canvas, art, source, area)
	center(style.shelfHeading, 1060, data.Name, ink)

	stats := data.Total
	if reading {
		stats = petReadingStats{}
		if key != "" && key == data.BookKey {
			stats = data.Book
		}
	}
	cards := petRestCards(labels, stats, data.Health, r.language)
	updatedY := 1506
	if reading {
		position, _ := r.sleepBookPosition()
		current := int(r.restProgress(position))
		paintRestProgress(canvas, style, r.book.title, &current, true)
		pageY := 1492
		if len(cards) == 0 {
			petRestPanel(canvas, image.Rect(64, 1262, 1188, 1412))
			paintRestPending(canvas, style, labels.pending)
		} else {
			// Mantém a composição aprovada dos cartões com dados.
			pageY = 1552
			for i, card := range cards {
				x := 64 + i*1140/len(cards)
				right := 64 + (i+1)*1140/len(cards) - 22
				limit := right - x - 60
				petRestPanel(canvas, image.Rect(x, 1260, right, 1478))
				write(canvas, style.label, x+30, 1322, card.title, ink)
				face := restCardValueFace(style, card.value, limit)
				write(canvas, face, x+30, 1408, ellipsis(face, card.value, limit), ink)
			}
		}
		center(style.detail, pageY, fmt.Sprintf(r.labels.sleepPosition, position+1, len(r.pages)), ink)
		updatedY = pageY + 62
	} else {
		paintRestProgress(canvas, style, labels.progress, data.Progress, false)
		rect(canvas, image.Rect(96, 1244, 1156, 1248), ink)
		if len(cards) == 0 {
			paintRestPending(canvas, style, labels.pending)
		}
		for i, card := range cards {
			x := 96 + i*1068/len(cards)
			if i > 0 {
				rect(canvas, image.Rect(x-28, 1264, x-24, 1388), ink)
			}
			paintRestCard(canvas, style, card, x, 1068/len(cards)-40)
		}
	}
	if date, err := time.Parse(time.DateOnly, data.Date); err == nil {
		format := "02/01/2006"
		if r.language == "en" {
			format = "01/02/2006"
		}
		center(style.detail, updatedY, fmt.Sprintf(labels.sync, date.Format(format)), muted)
	}
	return canvas
}

func paintRestSprite(canvas, art *image.Gray, source, area image.Rectangle) {
	if source.Empty() {
		return
	}
	scale := min(float64(area.Dx())/float64(source.Dx()), float64(area.Dy())/float64(source.Dy()))
	size := image.Pt(max(1, int(float64(source.Dx())*scale)), max(1, int(float64(source.Dy())*scale)))
	topLeft := image.Pt((width-size.X)/2, area.Min.Y+(area.Dy()-size.Y)/2)
	resize.NearestNeighbor.Scale(canvas, image.Rectangle{Min: topLeft, Max: topLeft.Add(size)}, art, source, resize.Src, nil)
}

type restCard struct{ title, value string }

func petRestCards(labels petRestLabels, stats petReadingStats, health, language string) []restCard {
	cards := make([]restCard, 0, 3)
	if stats.Minutes != nil && *stats.Minutes >= 0 {
		value := fmt.Sprintf("%.1f h", float64(*stats.Minutes)/60)
		if language != "en" {
			value = strings.Replace(value, ".", ",", 1)
		}
		cards = append(cards, restCard{labels.hours, value})
	}
	if stats.Days != nil && *stats.Days >= 0 {
		cards = append(cards, restCard{labels.days, fmt.Sprint(*stats.Days)})
	}
	if state := labels.states[health]; state != "" {
		cards = append(cards, restCard{labels.health, state})
	}
	return cards
}

func restCardValueFace(style *typography, value string, limit int) font.Face {
	if measure(style.shelfHeading, value) > limit {
		return style.ui
	}
	return style.shelfHeading
}

func paintRestCard(canvas *image.Gray, style *typography, card restCard, x, limit int) {
	write(canvas, style.label, x, 1306, card.title, ink)
	face := restCardValueFace(style, card.value, limit)
	write(canvas, face, x, 1368, ellipsis(face, card.value, limit), ink)
}

func paintRestPending(canvas *image.Gray, style *typography, message string) {
	paintSettingsIcon(canvas, image.Rect(104, 1300, 160, 1356), iconSync, ink)
	for i, line := range clippedLines(style.settingsDetail, message, 960) {
		write(canvas, style.settingsDetail, 184, 1320+i*44, line, ink)
	}
}

func paintRestProgress(canvas *image.Gray, style *typography, title string, basisPoints *int, reading bool) {
	bottom, count, barY := 1412, 26, 1190
	if reading {
		bottom, count, barY = 1236, 16, 1184
	}
	petRestPanel(canvas, image.Rect(64, 1100, 1188, bottom))
	label := ""
	if basisPoints != nil && *basisPoints >= 0 && *basisPoints <= 10000 {
		label = readingProgress(*basisPoints).percentLabel()
	}
	labelWidth := measure(style.shelfHeading, label)
	write(canvas, style.action, 96, barY-24, ellipsis(style.action, title, 1032-labelWidth), ink)
	if label == "" {
		return
	}
	write(canvas, style.shelfHeading, 1160-labelWidth, barY-22, label, ink)
	filled := (count*(*basisPoints) + 5000) / 10000
	for i := 0; i < count; i++ {
		x := 96 + i*38
		cell := image.Rect(x, barY, x+30, barY+26)
		rect(canvas, cell, ink)
		if i >= filled {
			rect(canvas, cell.Inset(3), white)
		}
	}
}
