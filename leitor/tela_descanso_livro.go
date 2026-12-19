package main

import (
	"fmt"
	"image"
	"time"

	resize "golang.org/x/image/draw"
)

func (r *reader) bookRestCards(now time.Time) []restCard {
	var cards []restCard
	last := r.session.last
	linked := r.sessionBookLinked()
	sameAccount := linked && last.Account == r.integrationSync.device.Account
	sameBook := last.Book == r.book.key && (last.Account == "" || sameAccount)
	word := r.pairingText
	const minutes = "%d min"
	if sameBook && last.Minutes > 0 && !now.Before(last.Ended) && now.Sub(last.Ended) <= sessionRestWindow {
		cards = append(cards, restCard{word("Última sessão", "Last session", "Última sesión"), fmt.Sprintf(minutes, last.Minutes)})
	}
	if sameAccount && last.TodaySecs > 0 && last.Ended.In(now.Location()).Format(time.DateOnly) == now.Format(time.DateOnly) {
		cards = append(cards, restCard{word("Hoje", "Today", "Hoy"), fmt.Sprintf(minutes, last.TodaySecs/60)})
	}
	if totals := r.accountReadingTotals(); totals != nil {
		cards = append(cards, restCard{word("Sequência", "Streak", "Racha"), r.readingStreakLabel(totals.streak)})
	}
	return cards
}

func (r *reader) paintBookRest(position int, now time.Time) *image.Gray {
	canvas, style := blank(), r.style
	paintMarkAt(canvas, style, image.Pt(width/2, 133), 512)
	const left, edge = 96, width - 96
	top := 820
	if cover := r.sleepCover(); cover != nil {
		area := image.Rect(452, 224, 812, 762)
		size := cover.Bounds().Size()
		scale := min(float64(area.Dx())/float64(size.X), float64(area.Dy())/float64(size.Y))
		fitted := image.Pt(max(1, int(float64(size.X)*scale)), max(1, int(float64(size.Y)*scale)))
		origin := area.Min.Add(area.Size().Sub(fitted).Div(2))
		resize.CatmullRom.Scale(canvas, image.Rectangle{Min: origin, Max: origin.Add(fitted)}, cover, cover.Bounds(), resize.Over, nil)
	} else {
		top = 680
	}
	write(canvas, style.label, left, top, r.labels.sleepReading, muted)
	title := clippedLines(style.chapter, r.book.title, edge-left)
	for i, line := range title {
		write(canvas, style.chapter, left, top+78+i*70, line, ink)
	}
	line := top + len(title)*70 + 68
	write(canvas, style.detail, left, line, ellipsis(style.detail, r.book.author, edge-left), muted)

	progress := r.pages[position].progress.percent()
	progressLabel := fmt.Sprintf("%d%%", progress)
	if progress == 0 && position > 0 {
		progressLabel = "<1%"
	}
	track := image.Rect(left, line+53, edge, line+65)
	paintShelfProgress(canvas, track, progress)
	write(canvas, style.detail, left, line+115, fmt.Sprintf(r.labels.sleepPosition, position+1, len(r.pages)), ink)
	write(canvas, style.detail, edge-measure(style.detail, progressLabel), line+115, progressLabel, ink)

	cards := r.bookRestCards(now)
	if len(cards) == 0 {
		return canvas
	}
	top = max(1300, line+168)
	rect(canvas, image.Rect(left, top, edge, top+2), rule)
	write(canvas, style.ui, left, top+56, r.pairingText("Estatísticas de leitura", "Reading statistics", "Estadísticas de lectura"), ink)
	const gap = 18
	column := (edge - left - gap*(len(cards)-1)) / len(cards)
	for i, card := range cards {
		x := left + i*(column+gap)
		area := image.Rect(x, top+80, x+column, top+208)
		rect(canvas, area, rule)
		rect(canvas, area.Inset(2), white)
		write(canvas, style.detail, x+18, top+129, ellipsis(style.detail, card.title, column-36), muted)
		write(canvas, style.ui, x+18, top+182, ellipsis(style.ui, card.value, column-36), ink)
	}
	return canvas
}
