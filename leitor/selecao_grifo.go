package main

import (
	"context"
	"fmt"
	"image"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	highlightHoldTime = 550 * time.Millisecond
	highlightMaxChars = 280
)

var (
	highlightCancel     = image.Rect(margin, readingFooterTop+8, 249, height-8)
	highlightDictionary = image.Rect(261, readingFooterTop+8, 475, height-8)
	highlightNote       = image.Rect(487, readingFooterTop+8, 660, height-8)
	highlightExtend     = image.Rect(672, readingFooterTop+8, 866, height-8)
	highlightSave       = image.Rect(878, readingFooterTop+8, right, height-8)
)

type highlightSelection struct {
	value    readingHighlight
	existing bool
	word     string
}

func (r *reader) holdReading(ctx context.Context, start, end image.Point, elapsed time.Duration, dragged bool) (bool, error) {
	if !r.reading || r.settings != settingsClosed || r.touchLocked || dragged || elapsed < highlightHoldTime ||
		movedBeyondQuickTap(start, end) || !start.In(bodyArea) || !end.In(bodyArea) ||
		start.In(foldTouchArea) || end.In(foldTouchArea) {
		return false, nil
	}
	at, ok := r.highlightAnchorAt(start)
	if !ok {
		return true, nil
	}
	section := r.book.chapters[r.pages[r.current].chapter]
	selected := highlightSelection{value: sentenceAt(section, at)}
	for _, h := range r.highlights {
		if highlightContains(h, at) {
			selected = highlightSelection{value: h, existing: true}
			break
		}
	}
	for _, note := range r.notes {
		if !note.Deleted && highlightContains(note.Range, at) && note.Range.validFor(r.book) {
			selected.value = note.Range
			selected.existing = slices.Contains(r.highlights, note.Range)
			break
		}
	}
	if !selected.value.validFor(r.book) {
		return true, nil
	}
	selected.word = dictionaryWordAt(section, at)
	r.hideQuickHandle()
	r.highlightDraft = selected
	r.settings, r.settingsNotice = settingsHighlight, ""
	return true, r.show(ctx, false)
}

func (r *reader) highlightAnchorAt(point image.Point) (anchor, bool) {
	if r.book == nil || len(r.pages) == 0 {
		return anchor{}, false
	}
	page := r.pages[r.current]
	section := r.book.chapters[page.chapter]
	face, options := r.layoutFace(), r.readingOptions.normalized()
	metrics := face.Metrics()
	for _, row := range page.lines {
		if point.Y < row.y-metrics.Ascent.Ceil() || point.Y >= row.y+metrics.Descent.Ceil() {
			continue
		}
		left, spacing, stretch, gaps := readingLineLayout(face, row, options, r.bookStroke)
		if point.X < left || point.X >= highlightLineX(face, row.text, len(row.text), left, spacing, stretch, gaps) {
			continue
		}
		paragraph := section.paragraphs[row.at.Paragraph]
		at := row.at
		for offset := range paragraph[row.at.Byte:row.sourceEnd] {
			source := row.at.Byte + offset
			x := highlightLineX(face, row.text, textByteAt(row, paragraph, source), left, spacing, stretch, gaps)
			if x > point.X {
				break
			}
			at.Byte = source
		}
		return at, true
	}
	return anchor{}, false
}

func highlightContains(h readingHighlight, at anchor) bool {
	return h.Start.Chapter == at.Chapter &&
		(at.Paragraph > h.Start.Paragraph || at.Paragraph == h.Start.Paragraph && at.Byte >= h.Start.Byte) &&
		(at.Paragraph < h.End.Paragraph || at.Paragraph == h.End.Paragraph && at.Byte < h.End.Byte)
}

func sentenceAt(section chapter, at anchor) readingHighlight {
	text := section.paragraphs[at.Paragraph]
	start := 0
	for start < len(text) {
		end := sentenceEnd(text, start)
		if at.Byte < end {
			at.Byte = start
			last := at
			last.Byte = end
			return readingHighlight{Start: at, End: last}
		}
		next := strings.TrimLeftFunc(text[end:], unicode.IsSpace)
		start = len(text) - len(next)
	}
	return readingHighlight{}
}

func sentenceEnd(text string, start int) int {
	for offset, ch := range text[start:] {
		if !strings.ContainsRune(".!?…", ch) {
			continue
		}
		end := start + offset + utf8.RuneLen(ch)
		rest := strings.TrimLeft(text[end:], ".!?…’”»)]}\"'")
		next, _ := utf8.DecodeRuneInString(rest)
		if rest != "" && !unicode.IsSpace(next) {
			continue
		}
		if ch == '.' && rest != "" {
			before := text[start : start+offset]
			tag := strings.ToLower(before[strings.LastIndexByte(before, ' ')+1:])
			switch tag {
			case "sr", "sra", "srta", "dr", "dra", "prof", "mr", "mrs", "ms", "st":
				continue
			}
		}
		return len(text) - len(rest)
	}
	return len(text)
}

func extendHighlight(section chapter, h readingHighlight) (readingHighlight, bool) {
	paragraph := h.End.Paragraph
	text := section.paragraphs[paragraph]
	next := strings.TrimLeftFunc(text[h.End.Byte:], unicode.IsSpace)
	if next == "" {
		paragraph++
		if paragraph >= len(section.paragraphs) {
			return h, false
		}
		text = section.paragraphs[paragraph]
		next = strings.TrimLeftFunc(text, unicode.IsSpace)
	}
	h.End.Paragraph = paragraph
	h.End.Byte = sentenceEnd(text, len(text)-len(next))
	return h, highlightCharCount(section, h) <= highlightMaxChars
}

func highlightCharCount(section chapter, h readingHighlight) int {
	count := 0
	for i := h.Start.Paragraph; i <= h.End.Paragraph; i++ {
		line := section.paragraphs[i]
		if i == h.End.Paragraph {
			line = line[:h.End.Byte]
		}
		if i == h.Start.Paragraph {
			line = line[h.Start.Byte:]
		} else {
			count++ // separator between paragraphs
		}
		count += utf8.RuneCountInString(line)
	}
	return count
}

func (r *reader) highlightCanvas() *image.Gray {
	canvas := r.readingCanvas(false)
	rect(canvas, image.Rect(0, readingFooterTop, width, height), white)
	face := r.style.ui
	section := r.book.chapters[r.pages[r.current].chapter]
	centeredButton(canvas, face, highlightCancel, r.labels.cancel, false)
	if r.highlightDraft.word != "" {
		centeredButton(canvas, face, highlightDictionary, r.pairingText("Dicionário", "Dictionary", "Diccionario"), false)
	}
	centeredButton(canvas, face, highlightNote, r.pairingText("Nota", "Note", "Nota"), false)
	if r.highlightDraft.existing {
		primaryButton(canvas, face, highlightSave, r.pairingText("Remover grifo", "Remove highlight", "Quitar resaltado"), false)
	} else {
		if _, ok := extendHighlight(section, r.highlightDraft.value); ok {
			centeredButton(canvas, face, highlightExtend, r.pairingText("+ Frase", "+ Sentence", "+ Frase"), false)
		}
		primaryButton(canvas, face, highlightSave, r.pairingText("Grifar", "Highlight", "Resaltar"), false)
	}
	message := r.settingsNotice
	if message == "" {
		label := r.pairingText("%d caracteres selecionados", "%d characters selected", "%d caracteres seleccionados")
		message = fmt.Sprintf(label, highlightCharCount(section, r.highlightDraft.value))
	}
	noticeArea := readingQuickStrip
	if r.integrationSync != nil {
		noticeArea.Max.X = interpretSelectionButton.Min.X - 16
		centeredButton(canvas, face, interpretSelectionButton, r.pairingText("Interpretar", "Interpret", "Interpretar"), false)
	}
	centeredText(canvas, r.style.settingsDetail, noticeArea, message, 94, ink)
	return canvas
}

func (r *reader) touchHighlight(ctx context.Context, point image.Point) error {
	switch {
	case point.In(interpretSelectionButton) && r.integrationSync != nil:
		return r.openInterpretation(ctx)
	case point.In(highlightNote):
		return r.openReadingNote(ctx)
	case point.In(highlightDictionary):
		return r.openDictionary(ctx)
	case point.In(highlightSave):
		if err := r.setHighlight(r.highlightDraft.value, !r.highlightDraft.existing); err != nil {
			r.settingsNotice = r.pairingText("Não foi possível salvar a alteração do grifo.", "Could not save the highlight change.", "No se pudo guardar el cambio del resaltado.")
			return r.show(ctx, false)
		}
	case point.In(highlightExtend):
		if !r.highlightDraft.existing {
			section := r.book.chapters[r.pages[r.current].chapter]
			if next, ok := extendHighlight(section, r.highlightDraft.value); ok {
				r.highlightDraft.value = next
				r.settingsNotice = ""
				return r.show(ctx, false)
			}
		}
		return nil
	case point.In(highlightCancel), point.In(bodyArea):
	default:
		return nil
	}
	r.highlightDraft = highlightSelection{}
	r.settings, r.settingsNotice = settingsClosed, ""
	return r.show(ctx, false)
}
