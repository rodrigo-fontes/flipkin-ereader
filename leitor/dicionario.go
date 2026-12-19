package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const dictionaryLinesPerPage = 15

type dictionaryView struct {
	word, filename string
	lines          []string
	notice         string
	page           int
}

type dictionaryResult struct {
	definitions []string
	err         error
}

func dictionaryWordAt(chapter chapter, at anchor) string {
	if !chapter.containsAnchor(at) {
		return ""
	}
	text := chapter.paragraphs[at.Paragraph]
	wordPart := func(ch rune) bool {
		return unicode.IsLetter(ch) || unicode.IsMark(ch) || strings.ContainsRune("-'’\u00ad", ch)
	}
	if ch, _ := utf8.DecodeRuneInString(text[at.Byte:]); !wordPart(ch) {
		return ""
	}
	start, end := at.Byte, at.Byte
	for start > 0 {
		ch, size := utf8.DecodeLastRuneInString(text[:start])
		if !wordPart(ch) {
			break
		}
		start -= size
	}
	for end < len(text) {
		ch, size := utf8.DecodeRuneInString(text[end:])
		if !wordPart(ch) {
			break
		}
		end += size
	}
	return strings.Trim(strings.ReplaceAll(text[start:end], "\u00ad", ""), "-'’")
}

func dictionaryLanguage(c chapter, b *book, readerLanguage string) string {
	for _, tag := range []string{c.language, b.language, readerLanguage} {
		normalized := strings.ToLower(strings.TrimSpace(tag))
		if i := strings.IndexAny(normalized, "-_"); i >= 0 {
			normalized = normalized[:i]
		}
		switch normalized {
		case "pt", "en", "es":
			return normalized
		}
	}
	return "pt"
}

func readDictionary(ctx context.Context, filename, word string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	word = norm.NFC.String(word)
	var matches []string
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		headword, definition, ok := strings.Cut(strings.TrimPrefix(scanner.Text(), "\ufeff"), "\t")
		if !ok || !strings.EqualFold(norm.NFC.String(strings.TrimSpace(headword)), word) {
			continue
		}
		definition = strings.TrimSpace(definition)
		if definition != "" && !slices.Contains(matches, definition) {
			matches = append(matches, definition)
		}
	}
	return matches, scanner.Err()
}

func (r *reader) openDictionary(ctx context.Context) error {
	word := r.highlightDraft.word
	if word == "" {
		return nil
	}
	section := r.book.chapters[r.pages[r.current].chapter]
	language := dictionaryLanguage(section, r.book, r.language)
	localName := filepath.Join("dicionarios", language+".tsv")
	filename := filepath.Join(filepath.Dir(r.data), localName)
	r.dictionary = dictionaryView{word: word, filename: localName}
	r.settings = settingsDictionary
	if _, native := r.panel.(regionDisplay); !native {
		definitions, err := readDictionary(ctx, filename, word)
		return r.finishDictionary(ctx, dictionaryResult{definitions, err}, true)
	}

	background, cancel := context.WithCancel(ctx)
	result := make(chan dictionaryResult, 1)
	r.dictionaryWork, r.dictionaryCancel = result, cancel
	if err := r.show(ctx, true); err != nil {
		r.cancelDictionary()
		return err
	}
	go func() {
		definitions, err := readDictionary(background, filename, word)
		result <- dictionaryResult{definitions, err}
	}()
	return nil
}

func (r *reader) cancelDictionary() {
	if r.dictionaryCancel != nil {
		r.dictionaryCancel()
	}
	r.dictionaryWork, r.dictionaryCancel = nil, nil
}

func (r *reader) finishDictionary(ctx context.Context, result dictionaryResult, redraw bool) error {
	r.cancelDictionary()
	if r.settings != settingsDictionary {
		return nil
	}
	view := &r.dictionary
	switch {
	case errors.Is(result.err, os.ErrNotExist):
		view.notice = fmt.Sprintf(r.pairingText(
			"Copie %s por USB para a pasta do FlipKin Reader.",
			"Copy %s by USB to the FlipKin Reader folder.",
			"Copia %s por USB en la carpeta de FlipKin Reader.",
		), view.filename)
	case result.err != nil:
		view.notice = r.pairingText("Não foi possível ler o dicionário.", "Could not read the dictionary.", "No se pudo leer el diccionario.")
	case len(result.definitions) == 0:
		view.notice = r.pairingText("Palavra não encontrada neste dicionário.", "Word not found in this dictionary.", "Palabra no encontrada en este diccionario.")
	default:
		for _, definition := range result.definitions {
			if len(view.lines) > 0 {
				view.lines = append(view.lines, "")
			}
			for _, row := range wrap(r.style.detail, definition, right-margin) {
				view.lines = append(view.lines, row.text)
			}
		}
	}
	if redraw {
		return r.show(ctx, true)
	}
	return nil
}

func (r *reader) dictionaryCanvas() *image.Gray {
	canvas := blank()
	style := r.style
	view := r.dictionary
	paintSettingsHeader(canvas, style, r.pairingText("Dicionário", "Dictionary", "Diccionario"))
	write(canvas, style.shelfHeading, margin, 336, ellipsis(style.shelfHeading, view.word, right-margin), ink)
	notice := view.notice
	if r.dictionaryWork != nil {
		notice = r.pairingText("Procurando…", "Looking up…", "Buscando…")
	}
	paintSettingsText(canvas, style, notice, margin, 440, right-margin)
	start := view.page * dictionaryLinesPerPage
	for i, row := range view.lines[start:min(start+dictionaryLinesPerPage, len(view.lines))] {
		write(canvas, style.detail, margin, 440+i*62, row, ink)
	}
	footer(canvas, style, r.labels.lighting.back, false)
	if view.page > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if start+dictionaryLinesPerPage < len(view.lines) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
	return canvas
}

func (r *reader) moveDictionary(ctx context.Context, direction int) error {
	view := &r.dictionary
	next := view.page + direction
	if next < 0 || next*dictionaryLinesPerPage >= len(view.lines) {
		return nil
	}
	view.page = next
	return r.show(ctx, false)
}

func (r *reader) touchDictionary(ctx context.Context, point image.Point) error {
	switch {
	case point.In(footerArea):
		r.cancelDictionary()
		r.settings = settingsHighlight
		return r.show(ctx, true)
	case point.In(chaptersPrevious):
		return r.moveDictionary(ctx, -1)
	case point.In(chaptersNext):
		return r.moveDictionary(ctx, 1)
	}
	return nil
}
