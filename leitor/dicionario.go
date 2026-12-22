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

	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

const dictionaryLinesPerPage = 15

type dictionaryView struct {
	guide               readingGuide
	entries             []guideEntry
	vocabularyStatus    string
	selectionAI         bool
	confirmSelectionAI  bool
	translation         bool
	translationLanguage string
	word, filename      string
	lines               []string
	notice              string
	page                int
	card                image.Rectangle
}

type dictionaryResult struct {
	entries     []guideEntry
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

func dictionaryLanguages(c chapter, b *book, readerLanguage string) []string {
	var candidates []string
	for _, value := range []string{c.language, b.language, readerLanguage, "pt"} {
		value = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-"))
		if value == "" || strings.ContainsFunc(value, func(ch rune) bool {
			return ch != '-' && (ch < 'a' || ch > 'z') && (ch < '0' || ch > '9')
		}) || strings.HasPrefix(value, "-") || strings.HasSuffix(value, "-") || strings.Contains(value, "--") {
			continue
		}
		tag, err := language.Parse(value)
		if err != nil {
			if !slices.Contains(candidates, value) {
				candidates = append(candidates, value)
			}
			continue
		}
		base, _ := tag.Base()
		if base.String() == "und" {
			continue
		}
		for _, name := range []string{value, strings.ToLower(tag.String()), base.String()} {
			if !slices.Contains(candidates, name) {
				candidates = append(candidates, name)
			}
		}
	}
	return candidates
}

func installedDictionaries(dir string, languages []string) []string {
	for _, tag := range languages {
		var files []string
		main := filepath.Join(dir, tag+".tsv")
		if info, err := os.Lstat(main); err == nil && info.Mode().IsRegular() {
			files = append(files, main)
		}
		pack := filepath.Join(dir, tag)
		if info, err := os.Lstat(pack); err == nil && info.IsDir() {
			if entries, err := os.ReadDir(pack); err == nil {
				for _, entry := range entries {
					if entry.Type().IsRegular() && strings.EqualFold(filepath.Ext(entry.Name()), ".tsv") {
						files = append(files, filepath.Join(pack, entry.Name()))
					}
				}
			}
		}
		if len(files) > 0 {
			return files
		}
	}
	return nil
}

func scanDictionary(ctx context.Context, filename string, visit func(string, string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		headword, definition, ok := strings.Cut(strings.TrimPrefix(scanner.Text(), "\ufeff"), "\t")
		if definition = strings.TrimSpace(definition); ok && definition != "" {
			visit(norm.NFC.String(strings.TrimSpace(headword)), definition)
		}
	}
	return scanner.Err()
}

func readDictionary(ctx context.Context, filename, word string) ([]string, error) {
	word = norm.NFC.String(word)
	var matches []string
	err := scanDictionary(ctx, filename, func(headword, definition string) {
		if strings.EqualFold(headword, word) && !slices.Contains(matches, definition) {
			matches = append(matches, definition)
		}
	})
	return matches, err
}

func findDictionaryDefinitions(ctx context.Context, dir string, languages []string, word string) ([]string, error) {
	files := installedDictionaries(dir, languages)
	if len(files) == 0 {
		return nil, os.ErrNotExist
	}
	var definitions []string
	for _, filename := range files {
		found, err := readDictionary(ctx, filename, word)
		if err != nil {
			return nil, err
		}
		for _, definition := range found {
			if !slices.Contains(definitions, definition) {
				definitions = append(definitions, definition)
			}
		}
	}
	return definitions, nil
}

func (r *reader) dictionarySource() (string, []string) {
	section := r.book.chapters[r.pages[r.current].chapter]
	return filepath.Join(filepath.Dir(r.data), "dicionarios"), dictionaryLanguages(section, r.book, r.language)
}

func (r *reader) canOpenDictionary() bool {
	if r.highlightDraft.word == "" {
		return false
	}
	directory, languages := r.dictionarySource()
	return len(installedDictionaries(directory, languages)) > 0
}

func (r *reader) openDictionary(ctx context.Context) error {
	word := r.highlightDraft.word
	if word == "" {
		return nil
	}
	directory, languages := r.dictionarySource()
	localName := filepath.Join("dicionarios", languages[0]+".tsv")
	r.dictionary = dictionaryView{word: word, filename: localName}
	if r.reading {
		r.dictionary.card = r.dictionaryCardArea()
	}
	return r.startLocalLookup(ctx, func(ctx context.Context) dictionaryResult {
		definitions, err := findDictionaryDefinitions(ctx, directory, languages, word)
		return dictionaryResult{definitions: definitions, err: err}
	})
}

func (r *reader) startLocalLookup(ctx context.Context, lookup func(context.Context) dictionaryResult) error {
	r.cancelDictionary()
	r.settings = settingsDictionary
	if _, native := r.panel.(regionDisplay); !native {
		return r.finishDictionary(ctx, lookup(ctx), true)
	}
	background, cancel := context.WithCancel(ctx)
	result := make(chan dictionaryResult, 1)
	r.dictionaryWork, r.dictionaryCancel = result, cancel
	go func() { result <- lookup(background) }()
	if err := r.show(ctx, false); err != nil {
		r.cancelDictionary()
		return err
	}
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
	case view.selectionAI && errors.Is(result.err, errUpdateReader):
		r.updateRequired = true
		view.notice = r.updateMessage()
	case view.selectionAI && result.err != nil:
		view.notice = r.interpretationError(result.err)
	case errors.Is(result.err, os.ErrNotExist):
		view.notice = fmt.Sprintf(r.pairingText(
			"Copie %s por USB para a pasta do FlipKin Reader.",
			"Copy %s by USB to the FlipKin Reader folder.",
			"Copia %s por USB en la carpeta de FlipKin Reader.",
		), view.filename)
	case result.err != nil:
		view.notice = r.pairingText("Não foi possível ler o dicionário.", "Could not read the dictionary.", "No se pudo leer el diccionario.")
	case view.guide != guideNone:
		view.entries = result.entries
		if len(view.entries) == 0 {
			if view.guide == guideMentions {
				view.notice = r.pairingText("Nenhuma menção anterior a esta palavra.", "No earlier mentions of this word.", "No hay menciones anteriores de esta palabra.")
			} else {
				view.notice = r.pairingText("Nenhuma definição para as palavras desta página.", "No definitions for words on this page.", "No hay definiciones para las palabras de esta página.")
			}
		}
	case len(result.definitions) == 0:
		view.notice = r.pairingText("Palavra não encontrada neste dicionário.", "Word not found in this dictionary.", "Palabra no encontrada en este diccionario.")
	default:
		lineWidth := right - margin
		if !view.card.Empty() {
			lineWidth = view.card.Dx() - 2*dictionaryCardPadding
		}
		definitions := result.definitions
		if view.translation && len(definitions) == 1 {
			definitions = strings.Split(definitions[0], "\n")
		}
		for _, definition := range definitions {
			if len(view.lines) > 0 {
				view.lines = append(view.lines, "")
			}
			for _, row := range wrap(r.style.detail, definition, lineWidth) {
				view.lines = append(view.lines, row.text)
			}
		}
	}
	if redraw {
		if !view.card.Empty() {
			return r.redrawArea(ctx, view.card)
		}
		return r.redrawArea(ctx, image.Rect(0, 388, width, height))
	}
	return nil
}

func (r *reader) dictionaryCanvas() *image.Gray {
	if r.dictionary.guide != guideNone {
		return r.readingGuideCanvas()
	}
	if !r.dictionary.card.Empty() {
		return r.dictionaryCardCanvas()
	}
	canvas := blank()
	style := r.style
	view := r.dictionary
	if view.translation && view.confirmSelectionAI {
		r.paintTranslationConsent(canvas)
		return canvas
	}
	if view.translation {
		paintSettingsHeader(canvas, style, r.pairingText("Tradução", "Translation", "Traducción"))
		write(canvas, style.ui, margin, 336, r.pairingText("Tradução gerada por IA", "AI-generated translation", "Traducción generada por IA"), ink)
	} else if view.selectionAI {
		paintSettingsHeader(canvas, style, r.pairingText("Interpretação", "Interpretation", "Interpretación"))
		if view.confirmSelectionAI {
			message := r.pairingText(
				"Para interpretar, o trecho selecionado será enviado ao Gemini gratuito. O Google pode usar esse conteúdo para melhorar seus produtos, inclusive com revisão humana. Evite enviar dados pessoais ou sensíveis.",
				"The selected passage will be sent to Gemini’s free service. Google may use this content to improve its products, including through human review. Avoid sending personal or sensitive information.",
				"El fragmento seleccionado se enviará al servicio gratuito de Gemini. Google puede usar ese contenido para mejorar sus productos, incluida la revisión humana. Evita enviar datos personales o sensibles.",
			)
			for i, row := range wrap(style.detail, message, right-margin) {
				write(canvas, style.detail, margin, 330+i*58, row.text, ink)
			}
			primaryButton(canvas, style.action, confirmSelectionAI, r.pairingText("Aceito e quero interpretar", "Agree and explain", "Acepto y quiero interpretar"), false)
			footer(canvas, style, r.labels.cancel, false)
			return canvas
		}
		write(canvas, style.ui, margin, 336, r.pairingText("Explicação gerada por IA", "AI-generated explanation", "Explicación generada por IA"), ink)
	} else {
		paintSettingsHeader(canvas, style, r.pairingText("Dicionário", "Dictionary", "Diccionario"))
		write(canvas, style.finishBook, margin, 336, ellipsis(style.finishBook, view.word, right-margin), ink)
	}
	notice := view.notice
	if r.dictionaryWork != nil {
		notice = r.pairingText("Procurando…", "Looking up…", "Buscando…")
		if view.translation {
			notice = r.pairingText("Traduzindo…", "Translating…", "Traduciendo…")
		} else if view.selectionAI {
			notice = r.pairingText("Preparando a explicação…", "Preparing the explanation…", "Preparando la explicación…")
		}
	}
	paintSettingsText(canvas, style, notice, margin, 440, right-margin)
	start := view.page * dictionaryLinesPerPage
	for i, row := range view.lines[start:min(start+dictionaryLinesPerPage, len(view.lines))] {
		write(canvas, style.detail, margin, 440+i*62, row, ink)
	}
	footer(canvas, style, r.pairingText("Voltar ao trecho", "Back to selection", "Volver al texto"), false)
	if pages := (len(view.lines) + dictionaryLinesPerPage - 1) / dictionaryLinesPerPage; pages > 1 {
		label := fmt.Sprintf("%d / %d", view.page+1, pages)
		write(canvas, style.settingsDetail, right-measure(style.settingsDetail, label), 1428, label, muted)
	}
	if view.page > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if start+dictionaryLinesPerPage < len(view.lines) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
	if r.canSaveVocabulary() {
		centeredButton(canvas, style.ui, dictionarySaveWord, r.saveVocabularyLabel(), false)
	}
	return canvas
}

func (r *reader) moveDictionary(ctx context.Context, direction int) error {
	view := &r.dictionary
	next := view.page + direction
	linesPerPage := dictionaryLinesPerPage
	if !view.card.Empty() {
		linesPerPage = dictionaryCardLines
	}
	total := len(view.lines)
	if view.guide != guideNone {
		total, linesPerPage = len(view.entries), guidePerScreen
	}
	if next < 0 || next*linesPerPage >= total {
		return nil
	}
	view.page = next
	if !view.card.Empty() {
		return r.redrawArea(ctx, view.card)
	}
	return r.show(ctx, false)
}

func (r *reader) touchDictionary(ctx context.Context, point image.Point) error {
	if guide := r.dictionary.guide; guide != guideNone {
		switch {
		case guide != guideMentions && point.In(guideMentionsTab):
			return r.openReadingGuide(ctx, guideMentions)
		case guide != guideGlossary && point.In(guideGlossaryTab):
			return r.openReadingGuide(ctx, guideGlossary)
		}
	}
	if r.canSaveVocabulary() && point.In(r.dictionarySaveArea()) {
		return r.saveVocabularyWord(ctx)
	}
	if r.dictionary.confirmSelectionAI {
		if r.dictionary.translation {
			for _, language := range translationLanguages {
				if point.In(language.button) {
					r.dictionary.translationLanguage = language.code
					return r.show(ctx, false)
				}
			}
			if point.In(confirmTranslation) {
				return r.sendSelectionAI(ctx)
			}
		} else if point.In(confirmSelectionAI) {
			return r.sendSelectionAI(ctx)
		}
	}
	if card := r.dictionary.card; !card.Empty() {
		switch {
		case !point.In(card), point.In(dictionaryCardClose(card)):
			return r.closeDictionary(ctx)
		case point.In(dictionaryCardPrevious(card)):
			return r.moveDictionary(ctx, -1)
		case point.In(dictionaryCardNext(card)):
			return r.moveDictionary(ctx, 1)
		}
		return nil
	}
	switch {
	case point.In(footerArea):
		return r.closeDictionary(ctx)
	case point.In(chaptersPrevious):
		return r.moveDictionary(ctx, -1)
	case point.In(chaptersNext):
		return r.moveDictionary(ctx, 1)
	}
	return nil
}

func (r *reader) closeDictionary(ctx context.Context) error {
	r.cancelDictionary()
	r.settings = settingsHighlight
	return r.show(ctx, false)
}
