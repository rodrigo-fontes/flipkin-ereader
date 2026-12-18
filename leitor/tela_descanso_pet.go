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
	rest, reading, progress, hours, days, health, sync string
	states                                             map[string]string
}

var petRestTranslations = map[string]petRestLabels{
	"pt": {"Em descanso", "Leitura atual", "Progresso", "Horas", "Dias", "Saúde", "Atualizado em %s",
		map[string]string{"bem": "Bem", "ovo": "Ovo", "fome": "Com fome", "doente": "Doente", "hiberna": "Hibernando"}},
	"en": {"Resting", "Current reading", "Progress", "Hours", "Days", "Health", "Updated %s",
		map[string]string{"bem": "Well", "ovo": "Egg", "fome": "Hungry", "doente": "Sick", "hiberna": "Hibernating"}},
	"es": {"En reposo", "Lectura actual", "Progreso", "Horas", "Días", "Salud", "Actualizado el %s",
		map[string]string{"bem": "Bien", "ovo": "Huevo", "fome": "Con hambre", "doente": "Enfermo", "hiberna": "Hibernando"}},
}

func petRestPanel(canvas *image.Gray, area image.Rectangle) {
	// Os cantos em degrau seguem a referência aprovada.
	box := func(bounds image.Rectangle, shade color.Gray) {
		rect(canvas, image.Rect(bounds.Min.X+10, bounds.Min.Y, bounds.Max.X-10, bounds.Max.Y), shade)
		rect(canvas, image.Rect(bounds.Min.X, bounds.Min.Y+10, bounds.Max.X, bounds.Max.Y-10), shade)
	}
	box(area.Add(image.Pt(10, 10)), ink)
	box(area, ink)
	box(area.Inset(5), white)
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
	bubble := image.Rect(64, 228, width-64, 380)
	petRestPanel(canvas, bubble)
	rect(canvas, image.Rect(272, 380, 316, 397), ink)
	rect(canvas, image.Rect(280, 376, 306, 388), white)
	status := labels.rest
	if reading {
		status = labels.reading
	}
	center(style.shelfHeading, 322, status, ink)

	area := image.Rect(240, 432, width-240, 946)
	scale := min(float64(area.Dx())/float64(source.Dx()), float64(area.Dy())/float64(source.Dy()))
	size := image.Pt(max(1, int(float64(source.Dx())*scale)), max(1, int(float64(source.Dy())*scale)))
	topLeft := image.Pt((width-size.X)/2, area.Min.Y+(area.Dy()-size.Y)/2)
	resize.NearestNeighbor.Scale(canvas, image.Rectangle{Min: topLeft, Max: topLeft.Add(size)}, art, source, resize.Src, nil)
	center(style.shelfHeading, 1030, data.Name, ink)

	amount := func(value *int) string {
		if value == nil || *value < 0 {
			return "—"
		}
		return fmt.Sprint(*value)
	}
	hours := func(minutes *int) string {
		if minutes == nil || *minutes < 0 {
			return "—"
		}
		n := fmt.Sprintf("%.1f", float64(*minutes)/60)
		if r.language != "en" {
			n = strings.Replace(n, ".", ",", 1)
		}
		return n + " h"
	}
	health := labels.states[data.Health]
	if health == "" {
		health = "—"
	}
	progress := func(area image.Rectangle, title string, basisPoints *int, blocks bool) {
		petRestPanel(canvas, area)
		x := area.Min.X + 32
		label := "—"
		percent := 0
		valid := basisPoints != nil && *basisPoints >= 0 && *basisPoints <= 10000
		if valid {
			percent = *basisPoints
			label = fmt.Sprintf("%d%%", percent/100)
			if percent > 0 && percent < 100 {
				label = "<1%"
			}
		}
		labelWidth := measure(style.shelfHeading, label)
		write(canvas, style.action, x, area.Min.Y+63, ellipsis(style.action, title, area.Dx()-labelWidth-95), ink)
		write(canvas, style.shelfHeading, area.Max.X-32-labelWidth, area.Min.Y+65, label, ink)
		bar := image.Rect(x, area.Min.Y+88, area.Max.X-32, area.Min.Y+115)
		if !valid {
			return
		}
		if blocks {
			const count = 16
			step := min(38, bar.Dx()/count)
			filledWidth := step * count * percent / 10000
			for index := 0; index < count; index++ {
				cell := image.Rect(x+step*index, bar.Min.Y, x+step*(index+1)-5, bar.Max.Y)
				rect(canvas, cell, ink)
				inside := cell.Inset(3)
				fill := max(0, min(inside.Dx(), filledWidth-step*index))
				rect(canvas, image.Rect(inside.Min.X+fill, inside.Min.Y, inside.Max.X, inside.Max.Y), white)
			}
			return
		}
		rect(canvas, bar, ink)
		inside := bar.Inset(3)
		rect(canvas, inside, white)
		rect(canvas, image.Rect(inside.Min.X, inside.Min.Y, inside.Min.X+inside.Dx()*percent/10000, inside.Max.Y), ink)
	}
	if reading {
		current := int(r.pages[r.current].progress)
		progress(image.Rect(64, 1100, width-64, 1234), r.book.title, &current, true)
		var stats petReadingStats
		if key != "" && key == data.BookKey {
			stats = data.Book
		}
		for i, card := range []struct{ title, value string }{
			{labels.hours, hours(stats.Minutes)}, {labels.days, amount(stats.Days)}, {labels.health, health},
		} {
			x := 64 + i*380
			petRestPanel(canvas, image.Rect(x, 1260, x+358, 1478))
			write(canvas, style.label, x+30, 1322, card.title, ink)
			write(canvas, style.shelfHeading, x+30, 1408, ellipsis(style.shelfHeading, card.value, 298), ink)
		}
		center(style.detail, 1552, fmt.Sprintf(r.labels.sleepPosition, r.current+1, len(r.pages)), ink)
	} else {
		progress(image.Rect(64, 1126, 693, 1458), labels.progress, data.Progress, false)
		panel := image.Rect(729, 1126, width-64, 1458)
		petRestPanel(canvas, panel)
		for i, row := range []struct{ title, value string }{
			{labels.hours, hours(data.Total.Minutes)}, {labels.days, amount(data.Total.Days)}, {labels.health, health},
		} {
			y := 1206 + i*96
			write(canvas, style.label, panel.Min.X+22, y, row.title, ink)
			write(canvas, style.ui, panel.Min.X+190, y, ellipsis(style.ui, row.value, panel.Dx()-216), ink)
		}
	}
	if date, err := time.Parse(time.DateOnly, data.Date); err == nil {
		format := "02/01/2006"
		if r.language == "en" {
			format = "01/02/2006"
		}
		center(style.detail, 1614, fmt.Sprintf(labels.sync, date.Format(format)), muted)
	}
	return canvas
}
