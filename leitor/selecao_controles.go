package main

import (
	"image"
	"slices"
)

// A stem sits outside each glyph. The offset grip points away from the
// selection so even a single narrow letter can be read between the two.
func (r *reader) paintHighlightHandles(canvas *image.Gray) {
	start, end := r.highlightHandles()
	metrics := r.layoutFace().Metrics()
	lineHeight := metrics.Ascent.Ceil() + metrics.Descent.Ceil()
	handle := func(at image.Point, side int) {
		if at == (image.Point{}) {
			return
		}
		stem := image.Rect(at.X, at.Y, at.X+side*5, at.Y-side*lineHeight)
		rect(canvas, stem.Intersect(r.screenGeometry().body()), ink)
		center := at.Add(image.Pt(10*side, 6*side))
		roundedAction(canvas, image.Rect(-15, -15, 15, 15).Add(center), 15, white)
		roundedAction(canvas, image.Rect(-13, -13, 13, 13).Add(center), 13, ink)
	}
	handle(start, -1)
	handle(end, 1)
}

func (r *reader) paintHighlightTools(canvas *image.Gray) {
	style, words := r.style, r.pairingText
	g := r.screenGeometry()
	// Keep the frequently used actions together, with one filled target for
	// a local highlight. Neither deletion nor sharing is the default.
	rect(canvas, image.Rect(margin, g.footerTop(), g.w-margin, g.footerTop()+2), rule)
	center := g.bottomCenter(highlightCancel).Min.Add(highlightCancel.Size().Div(2))
	paintControlIcon(canvas, image.Rect(-32, -32, 32, 32).Add(center), iconClose, ink)
	tool := func(area image.Rectangle, icon settingsIcon, label string, enabled bool) {
		rect(canvas, image.Rect(area.Min.X, area.Min.Y+30, area.Min.X+2, area.Max.Y-30), rule)
		shade := ink
		if !enabled {
			shade = rule
		}
		x, y := area.Min.X+area.Dx()/2, area.Min.Y+35
		paintControlIcon(canvas, image.Rect(x-23, y-23, x+23, y+23), icon, shade)
		centeredText(canvas, style.settingsDetail, area, ellipsis(style.settingsDetail, label, area.Dx()-12), area.Min.Y+98, shade)
	}
	dictionary := words("Dicionário", "Dictionary", "Diccionario")
	canLookUp := r.canOpenDictionary()
	if r.highlightDraft.word != "" && !canLookUp {
		dictionary = words("Sem dicionário", "No dictionary", "Sin diccionario")
	}
	tool(g.bottomCenter(highlightDictionary), iconReading, dictionary, canLookUp)
	tool(g.bottomCenter(highlightContext), iconSearch, r.guideLabel(), r.highlightDraft.word != "")
	note := words("Anotar", "Add note", "Anotar")
	if slices.ContainsFunc(r.notes, func(n readingNote) bool {
		return !n.Deleted && !n.Citation && n.Range == r.highlightDraft.value
	}) {
		note = words("Ver nota", "View note", "Ver nota")
	}
	tool(g.bottomCenter(highlightNote), iconVersion, note, true)
	save := g.bottomCenter(highlightSave).Inset(12)
	if r.highlightDraft.existing && r.hasReadingCitation() {
		centeredButton(canvas, style.ui, save, words("Remover…", "Remove…", "Quitar…"), false)
	} else if r.highlightDraft.existing {
		centeredButton(canvas, style.ui, save, words("Remover grifo", "Remove highlight", "Quitar resaltado"), false)
	} else {
		primaryButton(canvas, style.action, save, words("Grifar", "Highlight", "Resaltar"), false)
	}

	if r.settingsNotice != "" {
		lines := clippedLines(style.settingsDetail, r.settingsNotice, g.w-2*margin-84)
		top := centeredBaseline(style.settingsDetail, readingQuickStrip) - 21*(len(lines)-1)
		for i, line := range lines {
			write(canvas, style.settingsDetail, margin, top+42*i, line, ink)
		}
		paintControlIcon(canvas, g.topRight(image.Rect(right-56, 26, right, 82)), iconClose, ink)
		return
	}
	extendArea := g.topCenter(highlightExtend)
	interpretArea := g.topCenter(interpretSelectionButton)
	translateArea := g.topCenter(translateSelectionButton)
	citationArea := g.topCenter(highlightCitation)
	selection := r.highlightDraft
	canQuote := r.canSyncReadingCitation()
	if !selection.existing {
		section := r.book.chapters[r.pages[r.current].chapter]
		_, extended := extendHighlight(section, selection.value)
		if extended {
			centeredButton(canvas, style.ui, extendArea.Inset(9), words("+ Frase", "+ Sentence", "+ Frase"), false)
		}
	} else {
		label := words("Grifo salvo", "Highlighted", "Resaltado")
		centeredText(canvas, style.ui, extendArea, label, centeredBaseline(style.ui, extendArea), ink)
	}

	hasAI := r.integrationSync != nil && r.interpretationBlock() == ""
	if hasAI {
		centeredButton(canvas, style.ui, interpretArea.Inset(10), words("Interpretar", "Explain", "Interpretar"), false)
		centeredButton(canvas, style.ui, translateArea.Inset(10), words("Traduzir", "Translate", "Traducir"), false)
	} else {
		middle := g.topCenter(highlightHint)
		hint := words("Arraste as alças", "Drag the handles", "Ajusta la selección")
		hintY := centeredBaseline(style.ui, middle)
		if r.integrationSync != nil {
			hintY = 44
			unavailable := words("IA indisponível", "AI unavailable", "IA no disponible")
			centeredText(canvas, style.settingsDetail, middle, unavailable, 85, muted)
		}
		centeredText(canvas, style.ui, middle, hint, hintY, ink)
	}
	if canQuote {
		area := citationArea.Inset(9)
		if r.hasReadingCitation() {
			selectedButton(canvas, style.ui, area, words("Citação salva", "Quote saved", "Cita guardada"), false)
		} else {
			centeredButton(canvas, style.ui, area, words("Salvar citação", "Save quote", "Guardar cita"), false)
		}
	} else if !selection.existing && r.readingNoteDestination() != "" {
		centeredText(canvas, style.settingsDetail, citationArea, words("Para citar, segure", "To quote, hold", "Para citar, mantén"), 44, muted)
		centeredText(canvas, style.settingsDetail, citationArea, words("o grifo salvo.", "the saved highlight.", "pulsado el resaltado."), 85, muted)
	}
}
