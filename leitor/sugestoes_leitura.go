package main

import (
	"context"
	"fmt"
	"image"
)

var shelfSuggestions = image.Rect(730, 207, 978, 296)

const shortReadingPages = 60

// Use existing catalogue data so opening suggestions doesn't scan EPUBs on the UI thread.
func (r *reader) readingSuggestions() [3]int {
	items := [3]int{-1, -1, -1}
	s := r.shelf
	if s == nil {
		return items
	}
	for i, b := range s.books {
		if b.completed {
			continue
		}
		if s.last.Path != "" && s.last.Path == b.path {
			items[0] = i
			continue
		}
		if b.counted && b.countedLayout == r.readingOptions.pageLayout() && b.pages > 0 && b.pages <= shortReadingPages &&
			(items[1] < 0 || b.pages < s.books[items[1]].pages) {
			items[1] = i
		}
	}
	for i, b := range s.books {
		if i == items[0] || i == items[1] || b.completed || !b.readAt.IsZero() {
			continue
		}
		items[2] = i
		break
	}
	return items
}

func (r *reader) readingSuggestionsCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.listTypography()
	text := r.pairingText
	paintSettingsHeader(canvas, style, text("O que ler agora?", "What to read next?", "¿Qué leer ahora?"))
	names := [3]string{
		text("Continuar", "Continue reading", "Seguir leyendo"),
		text("Uma leitura curta", "A short read", "Una lectura corta"),
		text("Redescobrir", "Rediscover", "Redescubrir"),
	}
	count := 0
	for kind, index := range r.readingSuggestions() {
		if index < 0 {
			continue
		}
		book := r.shelf.books[index]
		detail := book.title
		if kind == 1 {
			pages := fmt.Sprintf(text("%d pág.", "%d pp.", "%d págs."), book.pages)
			detail = pages + " · " + detail
		}
		paintSettingsEntry(canvas, style, r.chapterListRow(kind), names[kind], detail, iconReading, pressed)
		count++
	}
	if count == 0 {
		write(canvas, style.ui, margin, 296, text("Sem sugestões por enquanto.", "No suggestions yet.", "Todavía no hay sugerencias."), ink)
	}
	if readerFeaturePostcards {
		centeredButton(canvas, style.ui, suggestionsPostcards, text("Postais", "Postcards", "Postales"), false)
	}
	centeredButton(canvas, style.ui, suggestionsYear, text("Meu ano", "My year", "Mi año"), false)
	centeredButton(canvas, style.ui, suggestionsVocabulary, r.vocabularyLabel(), false)
	footer(canvas, style, r.labels.library, pressed == footerArea)
	return canvas
}

func (r *reader) touchReadingSuggestions(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		r.settings = settingsClosed
		return r.show(ctx, true)
	}
	if point.In(suggestionsVocabulary) {
		return r.openVocabulary(ctx)
	}
	if point.In(suggestionsYear) {
		return r.openReadingJournal(ctx, true)
	}
	if readerFeaturePostcards && point.In(suggestionsPostcards) {
		return r.openReadingJournal(ctx, false)
	}
	for kind, index := range r.readingSuggestions() {
		if index >= 0 && point.In(r.chapterListRow(kind)) {
			r.settings = settingsClosed
			return r.openShelfBook(ctx, index)
		}
	}
	return nil
}
