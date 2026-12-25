package main

import (
	"fmt"
	"image"
)

type readingGoalDay uint8

const (
	readingGoalUnknown readingGoalDay = iota
	readingGoalPending
	readingGoalMet
)

// Estado de exibição em memória. A resposta do servidor e a atualização
// deste estado serão definidas no contrato da conta.
type readingTotals struct {
	pairing string
	today   string
	streak  int
	week    [7]readingGoalDay
}

func (r *reader) accountReadingTotals() *readingTotals {
	if !r.sessionBookLinked() {
		return nil
	}
	return r.pairedReadingTotals()
}

// A meta, a sequência e a semana pertencem à conta. Só a tela de
// sessão exige também que o livro esteja vinculado.
func (r *reader) pairedReadingTotals() *readingTotals {
	client := r.integrationSync
	if client == nil || client.device.Token == "" {
		return nil
	}
	totals := client.readingTotals
	if totals == nil {
		return nil
	}
	current, err := loadPairedDevice(client.statePath)
	if err != nil || !current.samePairing(client.device) || totals.pairing != pairingCachePath(client.statePath, current, "totais") {
		return nil
	}
	return totals
}

func (r *reader) readingStreakLabel(days int) string {
	if days == 1 {
		return r.pairingText("1 dia", "1 day", "1 día")
	}
	return fmt.Sprintf(r.pairingText("%d dias", "%d days", "%d días"), days)
}

func paintReadingWeek(canvas *image.Gray, week [7]readingGoalDay, area image.Rectangle) {
	const side, gap = 24, 10
	x := area.Min.X + (area.Dx()-len(week)*side-(len(week)-1)*gap)/2
	y := area.Min.Y + (area.Dy()-side)/2
	for index, day := range week {
		left := x + index*(side+gap)
		box := image.Rect(left, y, left+side, y+side)
		switch day {
		case readingGoalMet:
			rect(canvas, box, ink)
		case readingGoalPending:
			rect(canvas, box, ink)
			rect(canvas, box.Inset(3), white)
		default:
			rect(canvas, image.Rect(left+5, y+10, left+side-5, y+14), muted)
		}
	}
}

func (r *reader) paintReadingTotalsBand(canvas *image.Gray, totals *readingTotals, area image.Rectangle) {
	style := r.style
	rect(canvas, image.Rect(area.Min.X, area.Min.Y, area.Max.X, area.Min.Y+2), rule)
	column := area.Dx() / 3
	for i, label := range []string{
		r.pairingText("Meta de hoje", "Today's goal", "Meta de hoy"),
		r.pairingText("Sequência", "Streak", "Racha"),
		r.pairingText("Semana", "Week", "Semana"),
	} {
		x := area.Min.X + i*column
		cell := image.Rect(x, area.Min.Y, x+column, area.Max.Y)
		centeredText(canvas, style.settingsDetail, cell, label, area.Min.Y+56, muted)
		switch i {
		case 0:
			centeredText(canvas, style.ui, cell, ellipsis(style.ui, totals.today, column-32), area.Min.Y+118, ink)
		case 1:
			centeredText(canvas, style.ui, cell, r.readingStreakLabel(totals.streak), area.Min.Y+118, ink)
		case 2:
			paintReadingWeek(canvas, totals.week, image.Rect(cell.Min.X, area.Min.Y+82, cell.Max.X, area.Min.Y+132))
		}
	}
}

func (r *reader) paintSessionRestWithTotals(art *image.Gray, petName, message string, totals *readingTotals) *image.Gray {
	canvas, style := blank(), r.style
	paintMarkAt(canvas, style, image.Pt(width/2, 133), 448)

	panel := image.Rect(152, 242, width-152, 388)
	roundedAction(canvas, panel, 8, ink)
	roundedAction(canvas, panel.Inset(3), 5, white)
	lines := clippedLines(style.detail, message, panel.Dx()-80)
	baseline := centeredBaseline(style.detail, panel) - (len(lines)-1)*23
	for i, line := range lines {
		centeredText(canvas, style.detail, panel, line, baseline+i*46, ink)
	}
	const tailX, tailSize, border = 470, 36, 3
	for offset := range tailSize {
		y := panel.Max.Y - border + offset
		end := tailX + tailSize - offset
		rect(canvas, image.Rect(tailX, y, end, y+1), ink)
		if end-tailX > 2*border {
			rect(canvas, image.Rect(tailX+border, y, end-border, y+1), white)
		}
	}

	paintRestSprite(canvas, art, petRestArt(art), image.Rect(320, 464, width-320, 920))
	centeredText(canvas, style.shelfHeading, canvas.Bounds(), ellipsis(style.shelfHeading, petName, right-margin), 1012, ink)
	if r.reading && r.book != nil && r.current >= 0 && r.current < len(r.pages) {
		percent := r.pages[r.current].progress.percent()
		progress := fmt.Sprintf("%d%%", percent)
		left, edge := margin+24, right-24
		write(canvas, style.ui, left, 1150, ellipsis(style.ui, r.book.title, edge-left-160), ink)
		write(canvas, style.ui, edge-measure(style.ui, progress), 1150, progress, ink)
		paintShelfProgress(canvas, image.Rect(left, 1180, edge, 1190), percent)
	}
	r.paintReadingTotalsBand(canvas, totals, image.Rect(margin, 1250, right, 1440))
	return canvas
}
