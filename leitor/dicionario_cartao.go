package main

import (
	"fmt"
	"image"
)

const (
	dictionaryCardHeight  = 606
	dictionaryCardPadding = 34
	dictionaryCardLines   = 6
)

func (r *reader) dictionaryCardArea() image.Rectangle {
	const gap = 28
	g := r.readingOptions.geometry()
	top, bottom := bodyArea.Min.Y+gap, g.footerTop()-gap
	start, end := r.highlightHandles()
	y := bottom - dictionaryCardHeight
	if end.Y != 0 && bottom-end.Y-gap >= dictionaryCardHeight {
		y = max(top, end.Y+gap)
	} else if start.Y-top-gap >= dictionaryCardHeight {
		y = start.Y - gap - dictionaryCardHeight
	} else if start.Y > (top+bottom)/2 {
		y = top
	}
	card := image.Rect(margin, y, g.w-margin, y+dictionaryCardHeight)
	metrics := r.layoutFace().Metrics()
	for _, row := range r.pages[r.current].lines {
		top := row.y - metrics.Ascent.Ceil() - r.bookStroke
		bottom := row.y + metrics.Descent.Ceil() + r.bookStroke
		if top < card.Min.Y && card.Min.Y < bottom {
			card.Min.Y = max(top, bodyArea.Min.Y)
		}
		if top < card.Max.Y && card.Max.Y < bottom {
			card.Max.Y = min(bottom, g.footerTop())
		}
	}
	return card
}

func dictionaryCardClose(card image.Rectangle) image.Rectangle {
	return image.Rect(card.Max.X-230, card.Min.Y+16, card.Max.X-24, card.Min.Y+122)
}

func dictionaryCardPrevious(card image.Rectangle) image.Rectangle {
	return image.Rect(card.Min.X+24, card.Max.Y-122, card.Min.X+310, card.Max.Y-18)
}

func dictionaryCardNext(card image.Rectangle) image.Rectangle {
	return image.Rect(card.Max.X-310, card.Max.Y-122, card.Max.X-24, card.Max.Y-18)
}

func (r *reader) dictionaryCardCanvas() *image.Gray {
	canvas := r.readingCanvas(false)
	view, style := r.dictionary, r.style
	card := view.card
	rect(canvas, r.readingOptions.geometry().footer(), white)
	rect(canvas, card, white)
	frame := card.Inset(10)
	roundedAction(canvas, frame, 14, ink)
	roundedAction(canvas, frame.Inset(4), 10, white)
	x := card.Min.X + dictionaryCardPadding
	titleWidth := dictionaryCardClose(card).Min.X - x - 15
	write(canvas, style.settingsDetail, x, card.Min.Y+49, r.pairingText("Dicionário", "Dictionary", "Diccionario"), muted)
	write(canvas, style.action, x, card.Min.Y+102, ellipsis(style.action, view.word, titleWidth), ink)
	centeredButton(canvas, style.ui, dictionaryCardClose(card), r.pairingText("Fechar", "Close", "Cerrar"), false)
	rect(canvas, image.Rect(x, card.Min.Y+120, card.Max.X-dictionaryCardPadding, card.Min.Y+122), rule)

	notice := view.notice
	if r.dictionaryWork != nil {
		notice = r.pairingText("Procurando…", "Looking up…", "Buscando…")
	}
	paintSettingsText(canvas, style, notice, x, card.Min.Y+169, card.Dx()-2*dictionaryCardPadding)
	start := view.page * dictionaryCardLines
	for i, line := range view.lines[start:min(start+dictionaryCardLines, len(view.lines))] {
		write(canvas, style.detail, x, card.Min.Y+169+53*i, line, ink)
	}
	pages := (len(view.lines) + dictionaryCardLines - 1) / dictionaryCardLines
	if pages > 1 {
		if view.page > 0 {
			centeredButton(canvas, style.ui, dictionaryCardPrevious(card), r.labels.previousPage, false)
		}
		if view.page+1 < pages {
			centeredButton(canvas, style.ui, dictionaryCardNext(card), r.labels.nextPage, false)
		}
		label := fmt.Sprintf("%d / %d", view.page+1, pages)
		write(canvas, style.settingsDetail, dictionaryCardClose(card).Min.X-measure(style.settingsDetail, label)-20, card.Min.Y+50, label, muted)
	}
	if r.canSaveVocabulary() {
		centeredButton(canvas, style.ui, r.dictionarySaveArea(), r.saveVocabularyLabel(), false)
	}
	return canvas
}
