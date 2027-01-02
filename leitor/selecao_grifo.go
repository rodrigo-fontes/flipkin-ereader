package main

import (
	"context"
	"image"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	highlightHoldTime = 320 * time.Millisecond
	highlightMaxChars = 280
	highlightDragSlop = 12
)

// Keep all actions outside the lines of the book. Neither rail moves as
// the selection grows, even when it reaches the first or last visible line.
var (
	highlightCancel     = image.Rect(margin, readingFooterTop, 184, height)
	highlightDictionary = image.Rect(184, readingFooterTop, 442, height)
	highlightContext    = image.Rect(442, readingFooterTop, 614, height)
	highlightNote       = image.Rect(614, readingFooterTop, 790, height)
	highlightSave       = image.Rect(806, readingFooterTop, right, height)

	highlightExtend     = image.Rect(margin, 0, 370, bodyArea.Min.Y)
	highlightCitation   = image.Rect(790, 0, right, bodyArea.Min.Y)
	highlightRemoveBoth = image.Rect(margin, readingFooterTop, width/2-10, height)
	highlightKeepBoth   = image.Rect(width/2+10, readingFooterTop, right, height)
)

// Sem o Contexto, a seleção mantém os três alvos largos de antes (#2897).
func highlightToolAreas() (dictionary, contextArea, note image.Rectangle) {
	if readerFeatureContext {
		return highlightDictionary, highlightContext, highlightNote
	}
	return image.Rect(184, readingFooterTop, 520, height), image.Rectangle{}, image.Rect(520, readingFooterTop, 790, height)
}

type highlightSelection struct {
	value          readingHighlight
	existing       bool
	word           string
	wordAt         anchor
	confirmRemoval bool
	deleteAccount  string
}

// A seleção temporária pertence ao contato até o dedo sair da tela. Um
// movimento deliberado antes do prazo devolve todo o gesto à navegação.
type highlightGesture struct {
	timer    <-chan time.Time
	deadline time.Time
	start    image.Point
	captured bool
	dragging bool
	adjust   int // -1: início, 1: fim, 0: nova seleção
	original highlightSelection
	notice   string
	base     readingHighlight
}

func (g *highlightGesture) begin(r *reader, point image.Point, now time.Time) {
	*g = highlightGesture{start: point}
	if !r.reading || r.touchLocked || r.book == nil || len(r.pages) == 0 {
		return
	}
	switch r.settings {
	case settingsClosed:
		if point.In(r.screenGeometry().body()) {
			g.deadline = now.Add(highlightHoldTime)
			g.timer = time.After(time.Until(g.deadline))
		}
	case settingsHighlight:
		if r.highlightDraft.confirmRemoval {
			return
		}
		start, end := r.highlightHandles()
		nearest := 46 * 46
		for i, center := range []image.Point{start, end} {
			d := point.Sub(center)
			if distance := d.X*d.X + d.Y*d.Y; center != (image.Point{}) && distance <= nearest {
				nearest, g.adjust = distance, 2*i-1
			}
		}
		if g.adjust != 0 {
			g.captured = true
			g.original, g.notice = r.highlightDraft, r.settingsNotice
			g.base = g.original.value
		}
	}
}

func (g *highlightGesture) cancel(r *reader) bool {
	redraw := g.captured && r.settings == settingsHighlight
	if redraw {
		r.highlightDraft, r.settingsNotice = g.original, g.notice
		if g.adjust == 0 {
			r.settings = settingsClosed
		}
	}
	*g = highlightGesture{}
	return redraw
}

func (g *highlightGesture) open(r *reader) bool {
	at, ok := r.highlightAnchorAt(g.start, false)
	if !ok {
		return false
	}
	section := r.book.chapters[r.pages[r.current].chapter]
	g.base = wordRangeAt(section, at)
	selected := highlightSelection{value: g.base}
	account := r.annotationViewerAccount()
	for _, h := range r.highlights {
		if h.visibleFor(account) && highlightContains(h, at) {
			plain := h
			plain.Account = ""
			selected = highlightSelection{value: plain, existing: true}
			break
		}
	}
	for _, note := range r.notes {
		if note.visibleFor(account) && highlightContains(note.Range, at) && note.Range.validFor(r.book) {
			plain := note.Range
			plain.Account = ""
			selected.value = plain
			selected.existing = hasVisibleHighlight(r.highlights, plain, account)
			break
		}
	}
	if !selected.value.validFor(r.book) {
		return false
	}
	selected.wordAt = g.base.Start
	selected.word = dictionaryWordAt(section, selected.wordAt)
	r.hideQuickHandle()
	r.highlightDraft = selected
	r.settings, r.settingsNotice = settingsHighlight, ""
	return true
}

func movedForHighlight(start, end image.Point) bool {
	shift := end.Sub(start)
	return shift.X*shift.X+shift.Y*shift.Y > highlightDragSlop*highlightDragSlop
}

// O horário é o da entrada, inclusive se o e-ink atrasou o processamento do
// primeiro movimento ou da soltura.
func (g *highlightGesture) update(ctx context.Context, r *reader, point image.Point, now time.Time, release bool) (bool, error) {
	if release {
		defer func() { *g = highlightGesture{} }()
	}
	changed := false
	var dirty image.Rectangle
	if g.timer != nil {
		if now.Before(g.deadline) {
			if release || movedBeyondQuickTap(g.start, point) {
				g.timer = nil
			}
			return false, nil
		}
		g.timer = nil
		if r.settings != settingsClosed || !r.reading || r.touchLocked {
			return false, nil
		}
		g.captured = true
		changed = g.open(r)
	}
	if !g.captured || r.settings != settingsHighlight {
		return g.captured, nil
	}
	g.dragging = g.dragging || movedForHighlight(g.start, point)
	if g.dragging && g.base.validFor(r.book) {
		if at, ok := r.highlightAnchorAt(point, true); ok {
			section := r.book.chapters[r.pages[r.current].chapter]
			word := wordRangeAt(section, at)
			next := g.rangeTo(word)
			if next != r.highlightDraft.value && next.validFor(r.book) && highlightCharCount(section, next) <= highlightMaxChars {
				dirty = r.highlightRegion()
				r.highlightDraft = highlightSelection{value: next, existing: hasVisibleHighlight(r.highlights, next, r.annotationViewerAccount())}
				if next == word {
					r.highlightDraft.wordAt = next.Start
					r.highlightDraft.word = dictionaryWordAt(section, next.Start)
				}
				r.settingsNotice = ""
				changed = true
			}
		}
	}
	if release {
		if g.adjust != 0 && !g.dragging {
			return true, nil
		}
		if g.adjust == 0 && r.network != nil && r.integrationSync != nil && r.integrationSync.device.Token != "" {
			return true, r.startSettingsProbe(ctx, settingsHighlight)
		}
		return true, r.show(ctx, false)
	}
	if changed {
		// Durante o arrasto, atualiza só as linhas afetadas, sem flash. Os
		// comandos são desenhados uma vez, ao levantar o dedo.
		if panel, ok := r.panel.(regionDisplay); ok {
			g := r.screenGeometry()
			area := dirty.Union(r.highlightRegion()).Intersect(image.Rect(0, bodyArea.Min.Y, g.w, g.footerTop()))
			if area.Empty() {
				return true, nil
			}
			canvas := r.readingSelectionRegion(area)
			r.paintHighlightHandles(canvas)
			return true, r.presentRegion(ctx, panel, canvas, area)
		}
		canvas := r.readingCanvas(false)
		r.paintHighlightHandles(canvas)
		return true, r.panel.show(ctx, r.displayFrame(canvas), false)
	}
	return true, nil
}

func (g *highlightGesture) rangeTo(word readingHighlight) readingHighlight {
	if word == (readingHighlight{}) {
		return word
	}
	h := g.base
	before := func(a, b anchor) bool {
		return a.Paragraph < b.Paragraph || a.Paragraph == b.Paragraph && a.Byte < b.Byte
	}
	if g.adjust < 0 || g.adjust == 0 && before(word.Start, h.Start) {
		h.Start = word.Start
	} else {
		h.End = word.End
	}
	if !before(h.Start, h.End) {
		return word
	}
	return h
}

func selectionWordPart(ch rune) bool {
	return unicode.IsLetter(ch) || unicode.IsMark(ch) || unicode.IsNumber(ch) || strings.ContainsRune("-'’\u00ad", ch)
}

func wordRangeAt(section chapter, at anchor) readingHighlight {
	text := section.paragraphs[at.Paragraph]
	part := selectionWordPart
	// Espaço entre palavras ou pontuação: prefere a palavra à esquerda.
	if ch, _ := utf8.DecodeRuneInString(text[at.Byte:]); !part(ch) {
		if prev, n := utf8.DecodeLastRuneInString(text[:at.Byte]); part(prev) {
			at.Byte -= n
		} else if next := strings.IndexFunc(text[at.Byte:], part); next >= 0 {
			at.Byte += next
		} else {
			return readingHighlight{}
		}
	}
	start, end := at, at
	for start.Byte > 0 {
		ch, n := utf8.DecodeLastRuneInString(text[:start.Byte])
		if !part(ch) {
			break
		}
		start.Byte -= n
	}
	for end.Byte < len(text) {
		ch, n := utf8.DecodeRuneInString(text[end.Byte:])
		if !part(ch) {
			break
		}
		end.Byte += n
	}
	return readingHighlight{Start: start, End: end}
}

func (r *reader) highlightAnchorAt(point image.Point, drag bool) (anchor, bool) {
	page := r.pages[r.current]
	section := r.book.chapters[page.chapter]
	face, options := r.layoutFace(), r.readingOptions.normalized()
	metrics := face.Metrics()
	ascent, descent := metrics.Ascent.Ceil(), metrics.Descent.Ceil()
	var row line
	best := height * 2
	for _, candidate := range page.lines {
		distance := absSetting(point.Y - (candidate.y + (descent-ascent)/2))
		if distance < best && candidate.sourceEnd > candidate.at.Byte {
			row, best = candidate, distance
		}
	}
	if row.sourceEnd == 0 || !drag && best > max(options.lineSpacing(), ascent+descent)/2 {
		return anchor{}, false
	}
	left, spacing, stretch, gaps := readingLineLayout(face, row, options, r.bookStroke)
	if !drag && (point.X < left-12 || point.X >= highlightLineX(face, row.text, len(row.text), left, spacing, stretch, gaps)+12) {
		return anchor{}, false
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

func (r *reader) highlightHandles() (start, end image.Point) {
	page := r.pages[r.current]
	section := r.book.chapters[page.chapter]
	face, options := r.layoutFace(), r.readingOptions.normalized()
	metrics := face.Metrics()
	h := r.highlightDraft.value
	for _, row := range page.lines {
		if row.at.Chapter != h.Start.Chapter {
			continue
		}
		first := row.at.Paragraph == h.Start.Paragraph && row.at.Byte <= h.Start.Byte && h.Start.Byte < row.sourceEnd
		last := row.at.Paragraph == h.End.Paragraph && row.at.Byte < h.End.Byte && h.End.Byte <= row.sourceEnd
		if !first && !last {
			continue
		}
		left, spacing, stretch, gaps := readingLineLayout(face, row, options, r.bookStroke)
		x := func(at anchor) int {
			index := textByteAt(row, section.paragraphs[at.Paragraph], at.Byte)
			return highlightLineX(face, row.text, index, left, spacing, stretch, gaps)
		}
		if first {
			start = image.Pt(x(h.Start), row.y-metrics.Ascent.Ceil())
		}
		if last {
			end = image.Pt(x(h.End)+r.bookStroke, row.y+metrics.Descent.Ceil())
		}
	}
	return
}

func (r *reader) highlightRegion() image.Rectangle {
	g := r.screenGeometry()
	start, end := r.highlightHandles()
	if start == (image.Point{}) || end == (image.Point{}) {
		return image.Rect(0, bodyArea.Min.Y-26, g.w, g.footerTop()+26)
	}
	return image.Rect(0, start.Y-26, g.w, end.Y+26).Intersect(g.bounds())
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
	if h.Start.Chapter != section.href || h.End.Chapter != section.href || h.Start.Paragraph < 0 ||
		h.End.Paragraph < h.Start.Paragraph || h.End.Paragraph >= len(section.paragraphs) ||
		h.Start.Byte < 0 || h.Start.Byte > len(section.paragraphs[h.Start.Paragraph]) || h.End.Byte < 0 || h.End.Byte > len(section.paragraphs[h.End.Paragraph]) {
		return h, false
	}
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
	g := r.screenGeometry()
	rect(canvas, g.strip(), white)
	rect(canvas, g.footer(), white)
	if r.highlightDraft.confirmRemoval {
		question := r.pairingText("Remover o grifo e a citação do FlipKin?", "Remove the highlight and quote from FlipKin?", "¿Quitar el resaltado y la cita de FlipKin?")
		centeredText(canvas, r.style.ui, g.strip(), question, centeredBaseline(r.style.ui, readingQuickStrip), ink)
		centeredButton(canvas, r.style.ui, g.bottomCenter(highlightRemoveBoth).Inset(10), r.pairingText("Remover os dois", "Remove both", "Quitar ambos"), false)
		primaryButton(canvas, r.style.ui, g.bottomCenter(highlightKeepBoth).Inset(10), r.labels.cancel, false)
	} else {
		r.paintHighlightTools(canvas)
		r.paintHighlightHandles(canvas)
	}
	return canvas
}

func (r *reader) touchHighlight(ctx context.Context, point image.Point) error {
	g := r.screenGeometry()
	// A second tap in the same spot must never confirm a deletion.
	if r.highlightDraft.confirmRemoval && !point.In(g.bottomCenter(highlightRemoveBoth)) {
		if point.In(g.bottomCenter(highlightKeepBoth)) || point.In(g.body()) {
			r.highlightDraft.confirmRemoval, r.highlightDraft.deleteAccount = false, ""
			return r.show(ctx, false)
		}
		return nil
	}
	dictionaryArea, contextArea, noteArea := highlightToolAreas()
	switch {
	case point.In(g.bottomCenter(highlightSave)), r.highlightDraft.confirmRemoval:
		if r.highlightDraft.existing && !r.highlightDraft.confirmRemoval {
			if account := r.activeCitationAccount(r.highlightDraft.value); account != "" {
				r.highlightDraft.confirmRemoval, r.highlightDraft.deleteAccount = true, account
				r.settingsNotice = ""
				return r.show(ctx, false)
			}
		}
		if err := r.setHighlight(r.highlightDraft.value, !r.highlightDraft.existing); err != nil {
			r.highlightDraft.confirmRemoval, r.highlightDraft.deleteAccount = false, ""
			r.settingsNotice = r.pairingText("Não foi possível salvar a alteração do grifo.", "Could not save the highlight change.", "No se pudo guardar el cambio del resaltado.")
			return r.show(ctx, false)
		}
	case r.settingsNotice != "" && point.In(g.strip()):
		r.settingsNotice = ""
		return r.show(ctx, false)
	case point.In(g.topCenter(highlightCitation)) && r.canSyncReadingCitation() && !r.hasReadingCitation():
		return r.saveReadingCitation(ctx)
	case point.In(g.topCenter(interpretSelectionButton)) && r.canInterpretSelection():
		return r.openInterpretation(ctx)
	case contextArea != (image.Rectangle{}) && point.In(g.bottomCenter(contextArea)) && r.highlightDraft.word != "":
		return r.openReadingGuide(ctx, guideMentions)
	case point.In(g.bottomCenter(noteArea)):
		return r.openReadingNote(ctx)
	case point.In(g.bottomCenter(dictionaryArea)):
		if r.canOpenDictionary() {
			return r.openDictionary(ctx)
		}
		return nil
	case point.In(g.topCenter(highlightExtend)):
		if !r.highlightDraft.existing {
			section := r.book.chapters[r.pages[r.current].chapter]
			if next, ok := extendHighlight(section, r.highlightDraft.value); ok {
				r.highlightDraft.value = next
				r.highlightDraft.word = ""
				r.settingsNotice = ""
				return r.show(ctx, false)
			}
		}
		return nil
	case point.In(g.bottomCenter(highlightCancel)), point.In(g.body()):
	default:
		return nil
	}
	r.highlightDraft = highlightSelection{}
	r.settings, r.settingsNotice = settingsClosed, ""
	return r.show(ctx, false)
}
