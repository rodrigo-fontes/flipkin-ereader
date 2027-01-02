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
		if readerFeatureContext {
			x, y := area.Min.X+area.Dx()/2, area.Min.Y+35
			paintControlIcon(canvas, image.Rect(x-23, y-23, x+23, y+23), icon, shade)
			centeredText(canvas, style.settingsDetail, area, ellipsis(style.settingsDetail, label, area.Dx()-12), area.Min.Y+98, shade)
			return
		}
		const size = 48
		x := area.Min.X + (area.Dx()-measure(style.ui, label)-size-buttonIconGap)/2
		y := area.Min.Y + (area.Dy()-size)/2
		paintControlIcon(canvas, image.Rect(x, y, x+size, y+size), icon, shade)
		write(canvas, style.ui, x+size+buttonIconGap, centeredBaseline(style.ui, area), label, shade)
	}
	dictionaryArea, contextArea, noteArea := highlightToolAreas()
	dictionary := words("Dicionário", "Dictionary", "Diccionario")
	canLookUp := r.canOpenDictionary()
	if canLookUp && !r.hasInstalledDictionary() {
		dictionary = words("Sem dicionário", "No dictionary", "Sin diccionario")
	}
	tool(g.bottomCenter(dictionaryArea), iconReading, dictionary, canLookUp)
	if readerFeatureContext {
		tool(g.bottomCenter(contextArea), iconSearch, r.guideLabel(), r.highlightDraft.word != "")
	}
	note := words("Anotar", "Add note", "Anotar")
	if slices.ContainsFunc(r.notes, func(n readingNote) bool {
		return n.visibleFor(r.annotationViewerAccount()) && !n.Citation && n.Range == r.highlightDraft.value
	}) {
		note = words("Ver nota", "View note", "Ver nota")
	}
	tool(g.bottomCenter(noteArea), iconVersion, note, true)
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
	hintArea := g.topCenter(highlightExtend)
	if !r.highlightDraft.existing {
		hintArea = g.topCenter(highlightCitation)
		section := r.book.chapters[r.pages[r.current].chapter]
		if _, ok := extendHighlight(section, r.highlightDraft.value); ok {
			centeredButton(canvas, style.ui, g.topCenter(highlightExtend).Inset(10), words("+ Frase", "+ Sentence", "+ Frase"), false)
		}
	}
	if r.integrationSync != nil {
		area := g.topCenter(interpretSelectionButton).Inset(10)
		label := words("Interpretar com IA", "Explain with AI", "Interpretar con IA")
		if reason := r.interpretationBlock(); reason != "" {
			shade := lightButtons.paint(canvas, area, buttonDisabled)
			centeredText(canvas, style.ui, area, label, area.Min.Y+37, shade)
			centeredText(canvas, style.settingsDetail, area, reason, area.Max.Y-14, ink)
		} else {
			centeredButton(canvas, style.ui, area, label, false)
		}
	} else {
		hintArea = hintArea.Union(g.topCenter(interpretSelectionButton))
	}
	hint := words("Arraste as alças", "Drag the handles", "Ajusta la selección")
	centeredText(canvas, style.settingsDetail, hintArea, hint, centeredBaseline(style.settingsDetail, hintArea), muted)
	if r.canSyncReadingCitation() {
		area := g.topCenter(highlightCitation).Inset(10)
		if r.hasReadingCitation() {
			selectedButton(canvas, style.ui, area, words("Citação salva", "Quote saved", "Cita guardada"), false)
		} else {
			centeredButton(canvas, style.ui, area, words("Salvar citação", "Save quote", "Guardar cita"), false)
		}
	}
}
