package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"sync"
	"time"
	"weak"

	resize "golang.org/x/image/draw"
	"golang.org/x/image/font"
)

type petRestLabels struct {
	rest, reading, progress, hours, days, health, sync, pending, halfway                                  string
	today, goal, goalOne, pages, pageOne, week, readDays, streak, timeOff, available, availablePlural, of string
	states                                                                                                map[string]string
}

var petRestTranslations = map[string]petRestLabels{
	"pt": {rest: "Em descanso", reading: "Leitura atual", progress: "Progresso geral", hours: "Horas", days: "Dias", health: "Saúde", sync: "Atualizado em %s", pending: "Horas, dias e saúde aparecem depois da próxima sincronização.", halfway: "Você chegou à metade!",
		today: "Hoje", goal: "meta de %d pág.", goalOne: "meta de %d pág.", pages: "%d pág.", pageOne: "%d pág.", week: "Semana", readDays: "Dias lidos", streak: "Sequência", timeOff: "Folgas", available: "%d disponível", availablePlural: "%d disponíveis", of: "%d de %d",
		states: map[string]string{"bem": "Bem", "ovo": "Ovo", "fome": "Com fome", "doente": "Baixa", "hiberna": "Hibernando"}},
	"en": {rest: "Resting", reading: "Current reading", progress: "Overall progress", hours: "Hours", days: "Days", health: "Health", sync: "Updated %s", pending: "Hours, days and health will appear after the next sync.", halfway: "Halfway there!",
		today: "Today", goal: "goal %d pages", goalOne: "goal %d page", pages: "%d pages", pageOne: "%d page", week: "Week", readDays: "Days read", streak: "Streak", timeOff: "Time off", available: "%d available", availablePlural: "%d available", of: "%d of %d",
		states: map[string]string{"bem": "Well", "ovo": "Egg", "fome": "Hungry", "doente": "Low", "hiberna": "Hibernating"}},
	"es": {rest: "En reposo", reading: "Lectura actual", progress: "Progreso general", hours: "Horas", days: "Días", health: "Salud", sync: "Actualizado el %s", pending: "Las horas, los días y la salud aparecerán tras la próxima sincronización.", halfway: "¡Llegaste a la mitad!",
		today: "Hoy", goal: "meta %d págs.", goalOne: "meta %d pág.", pages: "%d págs.", pageOne: "%d pág.", week: "Semana", readDays: "Días leídos", streak: "Racha", timeOff: "Días libres", available: "%d disponible", availablePlural: "%d disponibles", of: "%d de %d",
		states: map[string]string{"bem": "Bien", "ovo": "Huevo", "fome": "Con hambre", "doente": "Baja", "hiberna": "Hibernando"}},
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

// Livro vazio identifica o progresso geral. O histórico só vive na memória do leitor.
type petRestTarget struct {
	account, book string
}

var petRestBelowHalf = struct {
	sync.Mutex
	seen map[weak.Pointer[reader]]map[petRestTarget]bool
}{seen: make(map[weak.Pointer[reader]]map[petRestTarget]bool)}

// Fora da sessão: ela é recriada na entrada USB e a passagem não pode sumir.
func (r *reader) restBelowHalf(target petRestTarget, below bool) bool {
	petRestBelowHalf.Lock()
	defer petRestBelowHalf.Unlock()
	owner := weak.Make(r)
	history := petRestBelowHalf.seen[owner]
	if history == nil {
		if !below {
			return false
		}
		for id := range petRestBelowHalf.seen {
			if id.Value() == nil {
				delete(petRestBelowHalf.seen, id)
			}
		}
		history = make(map[petRestTarget]bool)
		petRestBelowHalf.seen[owner] = history
	}
	pending := history[target]
	if below {
		history[target] = true
		return false
	}
	delete(history, target)
	if len(history) == 0 {
		delete(petRestBelowHalf.seen, owner)
	}
	return pending
}

func validRestProgress(bp *int) bool {
	return bp != nil && *bp >= 0 && *bp <= fullReadingProgress
}

func (r *reader) crossedRestHalf(bp *int, reading bool, key string) bool {
	if !validRestProgress(bp) {
		return false
	}
	var target petRestTarget
	if r.integrationSync != nil {
		target.account = r.integrationSync.device.Account
	}
	if reading {
		target.book = r.book.key
		if target.book == "" {
			target.book = key
		}
		if target.book == "" {
			return false
		}
	}
	return r.restBelowHalf(target, *bp < fullReadingProgress/2)
}

func petWeekReadDays(week []petDayPages) int {
	n := 0
	for _, d := range week {
		if d.Pages != nil && *d.Pages > 0 {
			n++
		}
	}
	return n
}

func (data *petPresentation) hasAccountProgress() bool {
	if data == nil {
		return false
	}
	_, hasDone := data.accountDayDone()
	return hasDone || data.accountDayGoalValue() != nil || len(data.Week) == 7 || data.Sequence != nil || data.TimeOff != nil
}

func (data *petPresentation) accountDayDone() (int, bool) {
	if data == nil {
		return 0, false
	}
	if data.Today != nil {
		return *data.Today, true
	}
	if data.Goals != nil && data.Goals.Day != nil && data.Goals.Day.Done != nil {
		return *data.Goals.Day.Done, true
	}
	return 0, false
}

func (data *petPresentation) accountDayGoalValue() *int {
	if data == nil || data.Goals == nil || data.Goals.Day == nil {
		return nil
	}
	return data.Goals.Day.Value
}

func formatPetPages(formatOne, formatMany string, n int) string {
	if n == 1 && formatOne != "" {
		return fmt.Sprintf(formatOne, n)
	}
	return fmt.Sprintf(formatMany, n)
}

func paintPetAccountProgress(canvas *image.Gray, style *typography, labels petRestLabels, data *petPresentation, startY int) int {
	left, right := 96, 1156
	y := startY

	// Meta do dia (hoje + metas.dia), em páginas.
	done, hasDone := data.accountDayDone()
	goalVal := data.accountDayGoalValue()
	if hasDone || goalVal != nil {
		if hasDone {
			write(canvas, style.label, left, y+44, labels.today, ink)
			valueX := left + measure(style.label, labels.today) + 24
			write(canvas, style.shelfHeading, valueX, y+44, formatPetPages(labels.pageOne, labels.pages, done), ink)
		}
		if goalVal != nil {
			goal := formatPetPages(labels.goalOne, labels.goal, *goalVal)
			goalY := y + 44
			if !hasDone {
				goalY = y + 38
			}
			write(canvas, style.detail, right-measure(style.detail, goal), goalY, goal, muted)
			if hasDone {
				bar := image.Rect(left, y+64, right, y+78)
				rect(canvas, bar, ink)
				rect(canvas, bar.Inset(2), white)
				if *goalVal > 0 {
					width := bar.Dx() - 4
					filled := width
					if done < *goalVal {
						// Proporção sem multiplicar dois inteiros grandes (overflow).
						filled = int(float64(done) / float64(*goalVal) * float64(width))
					}
					if filled < 0 {
						filled = 0
					}
					if filled > width {
						filled = width
					}
					if filled > 0 {
						rect(canvas, image.Rect(bar.Min.X+2, bar.Min.Y+2, bar.Min.X+2+filled, bar.Max.Y-2), ink)
					}
				} else if done > 0 {
					rect(canvas, image.Rect(bar.Min.X+2, bar.Min.Y+2, bar.Max.X-2, bar.Max.Y-2), ink)
				}
				y += 96
			} else {
				y += 56
			}
		} else {
			y += 64
		}
	}

	// Semana (7 dias) e dias lidos.
	if len(data.Week) == 7 {
		write(canvas, style.label, left, y+28, labels.week, ink)
		boxW, gap := 30, 8
		sx := left
		sy := y + 42
		for i, d := range data.Week {
			x := sx + i*(boxW+gap)
			cell := image.Rect(x, sy, x+boxW, sy+22)
			rect(canvas, cell, ink)
			if d.Pages == nil || *d.Pages <= 0 {
				rect(canvas, cell.Inset(3), white)
			}
		}
		read := petWeekReadDays(data.Week)
		summary := fmt.Sprintf(labels.readDays+": "+labels.of, read, len(data.Week))
		write(canvas, style.detail, sx+7*(boxW+gap)+14, y+60, summary, muted)
		y += 80
	}

	// Sequência e folgas (uma linha, sem empilhar).
	type kv struct{ k, v string }
	var items []kv
	if data.Sequence != nil {
		dayWord := strings.ToLower(labels.days)
		if *data.Sequence == 1 {
			dayWord = map[string]string{"dias": "dia", "days": "day", "días": "día"}[dayWord]
		}
		items = append(items, kv{labels.streak, fmt.Sprintf("%d %s", *data.Sequence, dayWord)})
	}
	if data.TimeOff != nil {
		label := labels.availablePlural
		if *data.TimeOff == 1 {
			label = labels.available
		}
		items = append(items, kv{labels.timeOff, fmt.Sprintf(label, *data.TimeOff)})
	}
	if len(items) > 0 {
		col := (right - left) / len(items)
		for i, item := range items {
			x := left + i*col
			text := item.k + ": " + item.v
			write(canvas, style.detail, x, y+38, ellipsis(style.detail, text, col-20), ink)
		}
		y += 54
	}
	return y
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
	status, title, progress := labels.rest, labels.progress, data.Progress
	var position int
	var known bool
	if reading {
		position, known = r.sleepBookPosition()
		status, title, progress = labels.reading, r.book.title, nil
		if known {
			current := int(r.restProgress(position))
			progress = &current
		}
	}
	if r.crossedRestHalf(progress, reading, key) {
		status = labels.halfway
	}
	center(style.shelfHeading, 322, status, ink)

	stats := data.Total
	if reading {
		stats = petReadingStats{}
		if key != "" && key == data.BookKey {
			stats = data.Book
		}
	}
	cards := petRestCards(labels, stats, data.Health, r.language)
	layout := computePetRestLayout(data, len(cards), reading)
	paintRestSprite(canvas, art, source, layout.artArea)
	center(style.shelfHeading, layout.nameY, data.Name, ink)

	paintPetProgress(canvas, style, title, progress, reading, art, source, layout.panelTop, layout.panelBottom)
	updatedY := layout.updatedY
	if reading {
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
		if known {
			center(style.detail, pageY, fmt.Sprintf(r.labels.sleepPosition, position+1, len(r.pages)), ink)
		}
		updatedY = pageY + 62
	} else {
		rect(canvas, image.Rect(96, layout.dividerY, 1156, layout.dividerY+4), ink)
		if layout.showAccount {
			yEnd := paintPetAccountProgress(canvas, style, labels, data, layout.contentStart)
			if len(cards) > 0 {
				yCards := yEnd + 10
				rect(canvas, image.Rect(96, yCards, 1156, yCards+2), rule)
				for i, card := range cards {
					x := 96 + i*1068/len(cards)
					if i > 0 {
						rect(canvas, image.Rect(x-28, yCards+18, x-24, yCards+98), ink)
					}
					write(canvas, style.label, x, yCards+50, card.title, ink)
					face := restCardValueFace(style, card.value, 1068/len(cards)-40)
					write(canvas, face, x, yCards+100, ellipsis(face, card.value, 1068/len(cards)-40), ink)
				}
			}
		} else if len(cards) == 0 {
			paintRestPending(canvas, style, labels.pending)
		} else {
			for i, card := range cards {
				x := 96 + i*1068/len(cards)
				if i > 0 {
					rect(canvas, image.Rect(x-28, 1264, x-24, 1388), ink)
				}
				paintRestCard(canvas, style, card, x, 1068/len(cards)-40)
			}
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
	topLeft := image.Pt(area.Min.X+(area.Dx()-size.X)/2, area.Min.Y+(area.Dy()-size.Y)/2)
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

type petRestLayout struct {
	showAccount  bool
	compact      bool
	artArea      image.Rectangle
	nameY        int
	panelTop     int
	panelBottom  int
	dividerY     int
	contentStart int
	updatedY     int
}

func computePetRestLayout(data *petPresentation, cardCount int, reading bool) petRestLayout {
	l := petRestLayout{
		showAccount:  !reading && data.hasAccountProgress(),
		artArea:      image.Rect(232, 396, width-232, 1009),
		nameY:        1060,
		panelTop:     1100,
		panelBottom:  1412,
		dividerY:     1244,
		contentStart: 1252,
		updatedY:     1506,
	}
	if reading {
		l.artArea = image.Rect(232, 462, width-232, 998)
		l.panelBottom = 1236
		return l
	}
	if !l.showAccount {
		return l
	}
	accountH := petAccountProgressHeight(data)
	extra := 24
	if cardCount > 0 {
		extra = 122 + 24
	}
	normalBottom := max(1412, l.contentStart+accountH+extra)
	if normalBottom > 1520 {
		l.compact = true
		l.artArea = image.Rect(232, 396, width-232, 800)
		l.nameY = 850
		l.panelTop = 930
		l.dividerY = 1074
		l.contentStart = 1082
		l.panelBottom = max(1412, l.contentStart+accountH+extra)
	} else {
		l.panelBottom = normalBottom
	}
	l.updatedY = l.panelBottom + 76
	return l
}

func petAccountProgressHeight(data *petPresentation) int {
	h := 0
	if data == nil {
		return 0
	}
	_, hasDone := data.accountDayDone()
	goalVal := data.accountDayGoalValue()
	if hasDone || goalVal != nil {
		if goalVal != nil {
			if hasDone {
				h += 96
			} else {
				h += 56
			}
		} else {
			h += 64
		}
	}
	if len(data.Week) == 7 {
		h += 80
	}
	if data.Sequence != nil || data.TimeOff != nil {
		h += 54
	}
	return h
}

func paintProgressPanel(canvas *image.Gray, style *typography, title string, basisPoints *int, reading bool, panelTop, panelBottom int) (int, int) {
	bottom, count, top := 1412, 26, 1100
	if reading {
		bottom, count, top = 1236, 16, 1100
	}
	if panelTop > 0 {
		top = panelTop
	}
	if panelBottom > bottom {
		bottom = panelBottom
	}
	barY := top + 90
	if reading {
		barY = top + 84
	}
	petRestPanel(canvas, image.Rect(64, top, 1188, bottom))
	label := ""
	if validRestProgress(basisPoints) {
		label = readingProgress(*basisPoints).percentLabel()
	}
	labelWidth := measure(style.shelfHeading, label)
	write(canvas, style.action, 96, barY-24, ellipsis(style.action, title, 1032-labelWidth), ink)
	if label == "" {
		return 0, 0
	}
	write(canvas, style.shelfHeading, 1160-labelWidth, barY-22, label, ink)
	return barY, count
}

// O fecho de sessão conserva as células originais, sem marcos.
func paintRestProgress(canvas *image.Gray, style *typography, title string, basisPoints *int, reading bool) {
	barY, count := paintProgressPanel(canvas, style, title, basisPoints, reading, 0, 0)
	if count == 0 {
		return
	}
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

func paintPetProgress(canvas *image.Gray, style *typography, title string, bp *int, reading bool, art *image.Gray, source image.Rectangle, panelTop, panelBottom int) {
	y, _ := paintProgressPanel(canvas, style, title, bp, reading, panelTop, panelBottom)
	if y == 0 {
		return
	}
	// As extremidades reservam meia miniatura. Os traços ficam abaixo dela,
	// inclusive quando o pet está exatamente sobre um dos três marcos.
	const left, span = 120, 1016
	x := left + (span*(*bp)+5000)/fullReadingProgress
	track := image.Rect(left, y+5, left+span, y+21)
	rect(canvas, track, ink)
	rect(canvas, track.Inset(3), white)
	rect(canvas, image.Rect(left, y+5, x, y+21), ink)
	for i := 1; i <= 3; i++ {
		mark := left + span*i/4
		rect(canvas, image.Rect(mark-4, y+33, mark+4, y+42), ink)
	}
	box := image.Rect(x-18, y-6, x+18, y+30)
	rect(canvas, box.Inset(-2), white)
	paintRestSprite(canvas, art, source, box)
}
