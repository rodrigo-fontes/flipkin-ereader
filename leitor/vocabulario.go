package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const vocabularyFile = "vocabulario.json"
const maxVocabularyCards = 500

var (
	suggestionsVocabulary = image.Rect(842, 1250, right, 1370)
	dictionarySaveWord    = image.Rect(margin, 1320, 580, 1440)
	vocabularyReveal      = image.Rect(margin, 1290, 722, 1410)
	vocabularyRemove      = image.Rect(742, 1290, right, 1410)
)

type vocabularyCard struct {
	Word, Source, Definition string
}

type vocabularyReview struct {
	cards              []vocabularyCard
	index              int
	revealed, removing bool
	err                error
}

func (r *reader) vocabularyLabel() string {
	return r.pairingText("Vocabulário", "Vocabulary", "Vocabulario")
}

func (r *reader) vocabularyPath() string {
	return filepath.Join(r.data, vocabularyFile)
}

func (r *reader) loadVocabulary() ([]vocabularyCard, error) {
	file, err := os.Open(r.vocabularyPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var cards []vocabularyCard
	err = json.NewDecoder(io.LimitReader(file, 6<<20)).Decode(&cards)
	return cards, err
}

func (r *reader) writeVocabulary(cards []vocabularyCard) error {
	return writeAtomic(r.data, r.vocabularyPath(), func(file *os.File) error {
		return json.NewEncoder(file).Encode(cards)
	})
}

func (r *reader) canSaveVocabulary() bool {
	view := r.dictionary
	return r.dictionaryWork == nil && !view.selectionAI && view.guide == guideNone && len(view.lines) > 0 && r.data != ""
}

func (r *reader) dictionarySaveArea() image.Rectangle {
	card := r.dictionary.card
	if card.Empty() {
		return dictionarySaveWord
	}
	return image.Rect(dictionaryCardPrevious(card).Max.X+16, card.Max.Y-122, dictionaryCardNext(card).Min.X-16, card.Max.Y-18)
}

func (r *reader) saveVocabularyLabel() string {
	if label := r.dictionary.vocabularyStatus; label != "" {
		return label
	}
	return r.pairingText("Guardar palavra", "Save word", "Guardar palabra")
}

func (r *reader) saveVocabularyWord(ctx context.Context) error {
	cards, err := r.loadVocabulary()
	view := &r.dictionary
	exists := false
	for _, card := range cards {
		if strings.EqualFold(card.Word, view.word) && card.Source == filepath.Base(view.filename) {
			exists = true
			break
		}
	}
	if err == nil && !exists {
		if len(cards) >= maxVocabularyCards {
			view.vocabularyStatus = r.pairingText("Lista cheia", "List full", "Lista llena")
			return r.redrawArea(ctx, r.dictionarySaveArea())
		}
		definition := strings.Join(view.lines, " ")
		runes := []rune(definition)
		if len(runes) > 2400 {
			definition = string(runes[:2400]) + "…"
		}
		cards = append(cards, vocabularyCard{view.word, filepath.Base(view.filename), definition})
		err = r.writeVocabulary(cards)
	}
	view.vocabularyStatus = r.pairingText("Palavra guardada", "Word saved", "Palabra guardada")
	if err != nil {
		view.vocabularyStatus = r.pairingText("Tentar novamente", "Try again", "Volver a intentar")
	}
	return r.redrawArea(ctx, r.dictionarySaveArea())
}

func (r *reader) openVocabulary(ctx context.Context) error {
	cards, err := r.loadVocabulary()
	r.vocabulary = vocabularyReview{cards: cards, err: err}
	r.settings = settingsVocabulary
	return r.show(ctx, true)
}

func (r *reader) vocabularyCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, view := blank(), r.listTypography(), r.vocabulary
	text := r.pairingText
	paintSettingsHeader(canvas, style, r.vocabularyLabel())
	footer(canvas, style, text("Sugestões", "Suggestions", "Sugerencias"), pressed == footerArea)
	if view.err != nil {
		write(canvas, style.ui, margin, 290, text("Não foi possível abrir ou salvar o vocabulário.", "Couldn't open or save vocabulary.", "No se pudo abrir o guardar el vocabulario."), ink)
	}
	if len(view.cards) == 0 {
		write(canvas, style.ui, margin, 420, text("Guarde palavras do dicionário para revisar aqui.", "Save dictionary words to review here.", "Guarda palabras del diccionario para repasar aquí."), ink)
		return canvas
	}
	word := view.cards[view.index]
	write(canvas, style.shelfHeading, margin, 440, ellipsis(style.shelfHeading, word.Word, right-margin), ink)
	write(canvas, style.settingsDetail, margin, 320, fmt.Sprintf("%d / %d", view.index+1, len(view.cards)), muted)
	if view.revealed {
		rows := wrap(style.detail, word.Definition, right-margin)
		for i, row := range rows[:min(12, len(rows))] {
			value := row.text
			if i == 11 && len(rows) > 12 {
				value = ellipsis(style.detail, value+"…", right-margin)
			}
			write(canvas, style.detail, margin, 533+i*58, value, ink)
		}
	}
	label := text("Ver significado", "Show meaning", "Ver significado")
	if view.revealed {
		label = text("Ocultar significado", "Hide meaning", "Ocultar significado")
	}
	centeredButton(canvas, style.ui, vocabularyReveal, label, false)
	remove := text("Tirar da lista", "Remove word", "Quitar palabra")
	if view.removing {
		remove = text("Confirmar remoção", "Confirm removal", "Confirmar eliminación")
	}
	centeredButton(canvas, style.ui, vocabularyRemove, remove, false)
	if view.index > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if view.index+1 < len(view.cards) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
	return canvas
}

func (r *reader) touchVocabulary(ctx context.Context, point image.Point) error {
	view := &r.vocabulary
	if point.In(footerArea) {
		r.settings = settingsReadingSuggestions
		r.vocabulary = vocabularyReview{}
		return r.show(ctx, false)
	}
	if len(view.cards) == 0 {
		return nil
	}
	switch {
	case point.In(vocabularyReveal):
		view.revealed, view.removing = !view.revealed, false
	case point.In(vocabularyRemove):
		if !view.removing {
			view.removing = true
			break
		}
		cards := append([]vocabularyCard(nil), view.cards[:view.index]...)
		cards = append(cards, view.cards[view.index+1:]...)
		view.err = r.writeVocabulary(cards)
		if view.err == nil {
			view.cards = cards
			view.index = max(0, min(view.index, len(cards)-1))
			view.revealed, view.removing = false, false
		}
	case point.In(chaptersPrevious) && view.index > 0:
		view.index--
		view.revealed, view.removing = false, false
	case point.In(chaptersNext) && view.index+1 < len(view.cards):
		view.index++
		view.revealed, view.removing = false, false
	default:
		return nil
	}
	return r.show(ctx, false)
}
