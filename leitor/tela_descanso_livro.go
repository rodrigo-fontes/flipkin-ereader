package main

import (
	"fmt"
	"image"
	"time"

	resize "golang.org/x/image/draw"
)

// O fecho vale para a sessão do livro aberto dentro da janela, com ou sem vínculo.
func (r *reader) restSessionVisible(now time.Time) bool {
	if r.book == nil {
		return false
	}
	last := r.session.last
	linked := r.sessionBookLinked()
	sameAccount := linked && last.Account == r.integrationSync.device.Account
	sameBook := last.Book == r.book.key && (last.Account == "" || sameAccount)
	return sameBook && last.Minutes > 0 && !now.Before(last.Ended) && now.Sub(last.Ended) <= sessionRestWindow
}

// Sem vínculo o fecho é neutro e convida a vincular; com vínculo não há convite.
func (r *reader) restLinkInvite() string {
	if r.sessionBookLinked() {
		return ""
	}
	client := r.integrationSync
	if client == nil || client.device.Token == "" {
		return r.pairingText("Pareie o Reader e vincule o livro para ter estatísticas.", "Pair the Reader and link the book for statistics.", "Empareja el Reader y vincula el libro para ver estadísticas.")
	}
	return r.pairingText("Vincule o livro no app FlipKin para ter estatísticas.", "Link the book in the FlipKin app for statistics.", "Vincula el libro en la app FlipKin para ver estadísticas.")
}

func (r *reader) bookRestCards(now time.Time) []restCard {
	var cards []restCard
	last := r.session.last
	linked := r.sessionBookLinked()
	word := r.pairingText
	const minutes = "%d min"
	if r.restSessionVisible(now) {
		cards = append(cards, restCard{word("Última sessão", "Last session", "Última sesión"), fmt.Sprintf(minutes, last.Minutes)})
	}
	if linked {
		if seconds := r.readingSeconds(r.integrationSync.device.Account, now); seconds > 0 {
			cards = append(cards, restCard{word("Hoje", "Today", "Hoy"), fmt.Sprintf(minutes, seconds/60)})
		}
	}
	if totals := r.accountReadingTotals(); totals != nil {
		cards = append(cards, restCard{word("Sequência", "Streak", "Racha"), r.readingStreakLabel(totals.streak)})
	}
	return cards
}

func (r *reader) paintBookRest(position int, now time.Time, cover *image.Gray) *image.Gray {
	canvas, style := blank(), r.style
	paintMarkAt(canvas, style, image.Pt(width/2, 133), 512)
	const left, edge = 96, width - 96
	top := 820
	if cover != nil {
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

	progress := r.restProgress(position)
	progressLabel := progress.percentLabel()
	track := image.Rect(left, line+53, edge, line+65)
	paintShelfProgress(canvas, track, progress.percent())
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
	if r.restSessionVisible(now) {
		if invite := r.restLinkInvite(); invite != "" {
			for i, line := range clippedLinesMax(style.detail, invite, edge-left, 2) {
				write(canvas, style.detail, left, top+252+i*40, line, muted)
			}
		}
	}
	return canvas
}
