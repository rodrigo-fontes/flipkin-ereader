package main

import (
	"context"
	"embed"
	"image"
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Open-font releases and static regular/bold instances are embedded at build time.
//
//go:embed recursos/fontes/*.ttf recursos/fontes/*.otf
var readingFonts embed.FS

type readingOptions struct {
	Landscape       bool `json:"paisagem,omitempty"`
	Family          int  `json:"fonte"`
	Size            int  `json:"tamanho"`
	Intensity       int  `json:"intensidade"`
	Align           int  `json:"alinhamento"`
	Spacing         int  `json:"entrelinha"`
	Margins         int  `json:"margens"`
	WordSpacing     int  `json:"espaco_palavras,omitempty"`
	ParagraphGap    int  `json:"espaco_paragrafos,omitempty"`
	ParagraphIndent int  `json:"recuo_paragrafo,omitempty"`
	NoHyphenation   bool `json:"sem_hifenizacao,omitempty"`
}

type readingFont struct {
	name, regular, bold string
}

const charisFamily = 3

var bookFaces = []readingFont{
	{"Inter", "", ""},
	{"Literata", "literata.ttf", "literata-bold.ttf"},
	{"Source Serif 4", "sourceserif4.ttf", "sourceserif4-bold.ttf"},
	charisFamily: {"Charis SIL", "charis-regular.ttf", "charis-bold.ttf"},
	{"EB Garamond", "ebgaramond.ttf", "ebgaramond-bold.ttf"},
	{"Atkinson Hyperlegible Next", "atkinsonhyperlegiblenext.ttf", "atkinsonhyperlegiblenext-bold.ttf"},
	{"Lexend", "lexend.ttf", "lexend-bold.ttf"},
	{"OpenDyslexic", "opendyslexic-regular.otf", "opendyslexic-bold.otf"},
	{"Bitter", "bitter.ttf", "bitter-bold.ttf"},
}

var bookSizes = []int{34, 37, 40, 44, 48, 53, 59, 66, 74, 84, 96, 110}
var defaultReadingOptions = readingOptions{Size: 44, Spacing: 1, Margins: 1}
var defaultReaderProfile = readingOptions{
	Family: charisFamily, Size: 48, Align: alignJustified, Spacing: 1, Margins: 1,
	ParagraphGap: 1, ParagraphIndent: 1,
}

const (
	alignLeft = iota
	alignRight
	alignJustified
)

func (p readingOptions) normalized() readingOptions {
	if !slices.Contains(bookSizes, p.Size) {
		return defaultReadingOptions
	}
	p.Family = min(max(p.Family, 0), len(bookFaces)-1)
	p.Intensity = min(max(p.Intensity, 0), 4)
	p.Align = min(max(p.Align, 0), 2)
	p.Spacing = min(max(p.Spacing, 0), 2)
	p.Margins = min(max(p.Margins, 0), 2)
	p.WordSpacing = min(max(p.WordSpacing, 0), 2)
	p.ParagraphGap = min(max(p.ParagraphGap, 0), 2)
	p.ParagraphIndent = min(max(p.ParagraphIndent, 0), 2)
	return p
}

func (p readingOptions) pageLayout() readingOptions {
	p = p.normalized()
	if p.Align == alignRight {
		p.Align = alignLeft
	}
	return p
}

func (p readingOptions) margin() int {
	return [...]int{65, 94, 144}[p.normalized().Margins]
}

func (p readingOptions) lineSpacing() int {
	p = p.normalized()
	return (p.Size*[...]int{55, 63, 73}[p.Spacing] + 22) / 44
}

func (p readingOptions) gapAfterParagraph() int {
	return (p.Size*[...]int{28, 12, 46}[p.ParagraphGap] + 22) / 44
}

func (p readingOptions) firstLineIndent() int {
	return p.Size * [...]int{0, 3, 4}[min(max(p.ParagraphIndent, 0), 2)] / 2
}

func (p readingOptions) strokeWidth() int {
	if p.Intensity >= 3 && (p.Family == 0 || bookFaces[p.Family].bold != "") {
		return p.Intensity - 3
	}
	return p.Intensity
}

func (p readingOptions) wordSpacingDelta(face font.Face) fixed.Int26_6 {
	if p.WordSpacing == 0 {
		return 0
	}
	advance, _ := face.GlyphAdvance(' ')
	return advance * [...]fixed.Int26_6{0, -18, 18}[p.WordSpacing] / 100
}

func (p readingOptions) openFace(style *typography) (font.Face, int, func(), error) {
	p = p.normalized()
	entry := bookFaces[p.Family]
	if p.Family == 0 && p.Size == 44 && p.Intensity < 3 {
		return style.book, p.Intensity, func() {}, nil
	}
	intensity := p.strokeWidth()
	filename := entry.regular
	files := readingFonts
	if p.Family == 0 {
		files = resources
		filename = "Inter-Regular.ttf"
		if p.Intensity >= 3 {
			filename = "Inter-Bold.ttf"
		}
	} else {
		if entry.bold != "" && p.Intensity >= 3 {
			filename = entry.bold
		}
		filename = "fontes/" + filename
	}
	faceOptions := &opentype.FaceOptions{Size: float64(p.Size), DPI: 72, Hinting: font.HintingFull}
	face, err := openReadingFace(files, filename, faceOptions)
	if err != nil {
		return nil, 0, nil, err
	}
	// Missing characters retain the same fallback in measuring and painting.
	fallback, err := opentype.NewFace(style.bookFont, faceOptions)
	if err != nil {
		_ = face.Close()
		return nil, 0, nil, err
	}
	result := readingFallback{Face: face, fallback: fallback}
	if p.Family == charisFamily {
		italicName := "fontes/charis-italic.ttf"
		if p.Intensity >= 3 {
			italicName = "fontes/charis-bolditalic.ttf"
		}
		result.italic, err = openReadingFace(readingFonts, italicName, faceOptions)
		if err != nil {
			result.close()
			return nil, 0, nil, err
		}
	}
	return result, intensity, result.close, nil
}

func openReadingFace(files embed.FS, filename string, options *opentype.FaceOptions) (font.Face, error) {
	data, err := files.ReadFile("recursos/" + filename)
	if err != nil {
		return nil, err
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return opentype.NewFace(parsed, options)
}

type readingFallback struct {
	font.Face
	fallback font.Face
	italic   font.Face
}

func (f readingFallback) close() {
	_ = f.Face.Close()
	_ = f.fallback.Close()
	if f.italic != nil {
		_ = f.italic.Close()
	}
}

func (f readingFallback) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	if _, ok := f.Face.GlyphAdvance(r); ok {
		return f.Face.Glyph(dot, r)
	}
	return f.fallback.Glyph(dot, r)
}

func (f readingFallback) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	if bounds, advance, ok := f.Face.GlyphBounds(r); ok {
		return bounds, advance, ok
	}
	return f.fallback.GlyphBounds(r)
}

func (f readingFallback) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	if advance, ok := f.Face.GlyphAdvance(r); ok {
		return advance, ok
	}
	return f.fallback.GlyphAdvance(r)
}

func (f readingFallback) Kern(r0, r1 rune) fixed.Int26_6 {
	_, first := f.Face.GlyphAdvance(r0)
	_, second := f.Face.GlyphAdvance(r1)
	if first && second {
		return f.Face.Kern(r0, r1)
	}
	if !first && !second {
		return f.fallback.Kern(r0, r1)
	}
	return 0
}

func (r *reader) layoutFace() font.Face {
	if r.bookFace != nil {
		return r.bookFace
	}
	return r.style.book
}

// Use the persisted anchor if it lies within this page. A change in
// typography may move that anchor to a different line inside a new page.
func (r *reader) activeAnchor() anchor {
	if len(r.pages) == 0 {
		return anchor{}
	}
	if r.viewAnchor.Chapter != "" {
		return r.viewAnchor
	}
	return r.pages[r.current].start
}

func (r *reader) applyReadingOptions(options readingOptions) error {
	options = options.normalized()
	if r.bookFace != nil && options.pageLayout() == r.readingOptions.pageLayout() {
		r.readingOptions = options
		return nil
	}
	face, intensity, closeFace, err := options.openFace(r.style)
	if err != nil {
		return err
	}
	r.installReadingLayout(options, face, intensity, closeFace, nil)
	return nil
}

func (r *reader) installReadingLayout(options readingOptions, face font.Face, intensity int, closeFace func(), prepared []page) {
	at := r.activeAnchor()
	oldSaved := r.saved >= 0
	if r.closeBookFace != nil {
		r.closeBookFace()
	}
	r.bookFace, r.bookStroke, r.closeBookFace = face, intensity, closeFace
	r.readingOptions = options
	if r.book == nil {
		return
	}
	if prepared == nil {
		prepared = paginateWithOptions(r.book, r.style, face, options)
	}
	r.pages = prepared
	r.readingPace = readingPace{}
	if current := findPage(r.pages, r.book.chapters, at); current >= 0 {
		r.current, r.viewAnchor = current, at
	} else {
		r.current, r.viewAnchor = 0, anchor{}
	}
	r.saved = -1
	if oldSaved {
		if saved, err := loadAnchor(r.position); err == nil {
			r.saved = findPage(r.pages, r.book.chapters, saved)
		}
	}
	r.updateShelfProgress()
}

func readingLineLayout(face font.Face, row line, options readingOptions, stroke int) (int, fixed.Int26_6, fixed.Int26_6, int) {
	margin := options.margin()
	left := margin + row.indent
	maxWidth := options.geometry().w - left - margin - stroke - row.overhang
	gaps := strings.Count(row.text, " ")
	spacing := options.wordSpacingDelta(face)
	textWidth := font.MeasureString(face, row.text) + fixed.Int26_6(gaps)*spacing
	leftover := fixed.I(maxWidth) - textWidth
	if options.Align == alignRight {
		left = max(margin, left+leftover.Round())
	}
	var stretch fixed.Int26_6
	if options.Align == alignJustified && gaps > 0 {
		natural, _ := face.GlyphAdvance(' ')
		gapWidth := max(fixed.Int26_6(0), natural+spacing)
		if leftover < 0 {
			stretch = max(leftover, -fixed.Int26_6(gaps)*(gapWidth*15/100))
		} else if !row.lastInParagraph {
			limit := fixed.Int26_6(gaps) * (gapWidth * 3 / 4)
			if gaps >= 5 {
				// A small extension on longer lines closes the ragged edge
				// without opening conspicuous gaps on lines with few words.
				limit += min(fixed.I(options.Size/3), fixed.Int26_6(gaps)*gapWidth/4)
			}
			stretch = min(leftover, limit)
		}
	}
	return left, spacing, stretch, gaps
}

func writeReadingLine(canvas *image.Gray, face font.Face, row line, options readingOptions, stroke int, shade color.Gray) {
	left, spacing, stretch, gaps := readingLineLayout(face, row, options, stroke)
	if len(row.emphasis) > 0 {
		writeEmphasizedLine(canvas, face, left, row, stroke, spacing, stretch, gaps, shade)
		return
	}
	if gaps == 0 || (spacing == 0 && stretch == 0) {
		writeReadingRun(canvas, face, left, row.y, row.text, stroke, shade)
		return
	}
	x := fixed.I(left)
	var wordIndex int
	remaining := row.text
	for {
		word, rest, more := strings.Cut(remaining, " ")
		shift := stretch * fixed.Int26_6(wordIndex) / fixed.Int26_6(gaps)
		if wordIndex > 0 {
			first, _ := utf8.DecodeRuneInString(word)
			x += face.Kern(' ', first)
		}
		writeReadingRun(canvas, face, (x + shift).Round(), row.y, word, stroke, shade)
		if !more {
			break
		}
		x += font.MeasureString(face, word+" ") + spacing
		wordIndex++
		remaining = rest
	}
}

func writeReadingRun(canvas *image.Gray, face font.Face, x, y int, text string, stroke int, shade color.Gray) {
	for offset := 0; offset <= stroke; offset++ {
		write(canvas, face, x+offset, y, text, shade)
	}
}

type typographyDraft struct {
	options   readingOptions
	face      font.Face
	stroke    int
	closeFace func()
}

func (r *reader) typographyOptions() readingOptions {
	if r.typographyDraft != nil {
		return r.typographyDraft.options
	}
	return r.readingOptions.normalized()
}

func (r *reader) typographyPreview() *image.Gray {
	draft := r.typographyDraft
	if draft == nil && r.readingOptions.Landscape {
		draft = &typographyDraft{options: r.readingOptions, face: r.layoutFace(), stroke: r.bookStroke}
	}
	if draft == nil || !draft.options.Landscape && draft.options.pageLayout() == r.readingOptions.normalized().pageLayout() {
		// A prévia só mostra linhas inteiras, com a mesma folga da composição nova.
		current := r.pages[r.current]
		face := r.layoutFace()
		for i, row := range current.lines {
			if row.y+face.Metrics().Descent.Ceil()+r.bookStroke > textPanel.Min.Y-30 {
				current.lines = current.lines[:i]
				break
			}
		}
		return paintPage(r.style, r.labels, r.book, []page{current}, 0, false, face, r.typographyOptions(), r.bookStroke, r.activeAnchor(), 0, r.touchLocked, "", r.readingMarks())
	}
	canvas := blank()
	at := r.activeAnchor()
	chapter := r.book.chapters[r.pages[r.current].chapter]
	hyphenation := r.book.hyphenation(chapter, draft.options)
	y := bodyArea.Min.Y + max(40, draft.options.Size-4)
	preview := draft.options
	preview.Landscape = false // O painel de ajustes permanece em retrato.
	limit := width - 2*draft.options.margin() - draft.stroke
	lastBaseline := textPanel.Min.Y - 30 - draft.face.Metrics().Descent.Ceil() - draft.stroke
	for index := at.Paragraph; index < len(chapter.paragraphs) && y <= lastBaseline; index++ {
		paragraph := chapter.paragraphs[index]
		start := 0
		if index == at.Paragraph {
			start = min(at.Byte, len(paragraph))
			paragraph = paragraph[start:]
		}
		// The panel only exposes the opening lines, even for very long paragraphs.
		if len(paragraph) > 4096 {
			paragraph = paragraph[:4096]
			for len(paragraph) > 0 && !utf8.ValidString(paragraph) {
				paragraph = paragraph[:len(paragraph)-1]
			}
		}
		indent := draft.options.firstLineIndent()
		if index == at.Paragraph && at.Byte != 0 {
			indent = 0
		}
		format := paragraphFormat{breaks: chapter.layout[index], base: start, hyphenation: hyphenation, justify: draft.options.Align == alignJustified}
		for _, row := range composeParagraph(draft.face, paragraph, limit, indent, draft.options.wordSpacingDelta(draft.face), format, chapter.emphasis[index], true) {
			if y > lastBaseline {
				return canvas
			}
			row.y = y
			writeReadingLine(canvas, draft.face, row, preview, draft.stroke, ink)
			y += draft.options.lineSpacing()
		}
		y += draft.options.gapAfterParagraph()
	}
	return canvas
}

func (r *reader) changeReadingOptions(ctx context.Context, options readingOptions) error {
	r.settingsNotice = ""
	options = options.normalized()
	draft := r.typographyDraft
	if draft == nil || draft.options == options {
		return nil
	}
	if draft.options.pageLayout() != options.pageLayout() {
		face, stroke, closeFace, err := options.openFace(r.style)
		if err != nil {
			r.settingsNotice = r.labels.readingControls.failed
			return r.show(ctx, false)
		}
		if draft.closeFace != nil {
			draft.closeFace()
		}
		draft.face, draft.stroke, draft.closeFace = face, stroke, closeFace
	}
	draft.options = options
	return r.show(ctx, false)
}

func (r *reader) startTypography(ctx context.Context) error {
	r.readingOptions = r.readingOptions.normalized()
	r.typographyDraft = &typographyDraft{options: r.readingOptions.normalized(), face: r.layoutFace(), stroke: r.bookStroke}
	if r.fontSamples == nil {
		r.fontSamples = make([]font.Face, len(bookFaces))
		for i := range bookFaces {
			options := readingOptions{Family: i, Size: 37, Spacing: 1, Margins: 1}
			face, _, release, err := options.openFace(r.style)
			if err == nil {
				r.fontSamples[i] = face
				r.closeSamples = append(r.closeSamples, release)
			}
		}
	}
	r.settings, r.textTab, r.settingsNotice = settingsTypography, textFonts, ""
	return r.show(ctx, true)
}

type typographyResult struct {
	pages []page
	err   error
}

func (r *reader) cancelTypographyWork() {
	if r.typographyCancel != nil {
		r.typographyCancel()
	}
	r.typographyCancel, r.typographyWork = nil, nil
}

func (r *reader) finishTypography(ctx context.Context, save bool) error {
	if !save {
		r.cancelTypographyWork()
		return r.completeTypography(ctx, false, nil, true)
	}
	draft := r.typographyDraft
	if _, native := r.panel.(regionDisplay); native && draft != nil && draft.options.pageLayout() != r.readingOptions.pageLayout() {
		if r.typographyWork != nil {
			return nil
		}
		background, cancel := context.WithCancel(ctx)
		results := make(chan typographyResult, 1)
		r.typographyWork, r.typographyCancel = results, cancel
		r.settingsNotice = ""
		if err := r.redrawArea(ctx, textFooter); err != nil {
			r.cancelTypographyWork()
			return err
		}
		volume, options := r.book, draft.options
		go func() {
			pages, err := preparePageMap(background, volume, options)
			results <- typographyResult{pages, err}
		}()
		return nil
	}
	return r.completeTypography(ctx, true, nil, true)
}

func (r *reader) finishTypographyWork(ctx context.Context, result typographyResult, redraw bool) error {
	r.cancelTypographyWork()
	if r.settings != settingsTypography || r.typographyDraft == nil {
		return nil
	}
	if result.err != nil {
		r.settingsNotice = r.labels.readingControls.failed
		if redraw {
			return r.redrawArea(ctx, textFooter)
		}
		return nil
	}
	return r.completeTypography(ctx, true, result.pages, redraw)
}

func (r *reader) completeTypography(ctx context.Context, save bool, prepared []page, redraw bool) error {
	draft := r.typographyDraft
	if draft != nil && save {
		prefs := loadReaderPreferences(r.data)
		prefs.Reading = draft.options
		if err := saveReaderPreferences(r.data, prefs); err != nil {
			r.settingsNotice = r.labels.readingControls.failed
			if redraw {
				return r.show(ctx, false)
			}
			return nil
		}
		if draft.options.pageLayout() == r.readingOptions.pageLayout() {
			r.readingOptions = draft.options
		} else {
			r.installReadingLayout(draft.options, draft.face, draft.stroke, draft.closeFace, prepared)
			draft.closeFace = nil
		}
	}
	if draft != nil && draft.closeFace != nil {
		draft.closeFace()
	}
	r.typographyDraft = nil
	r.settings, r.settingsNotice = settingsClosed, ""
	if redraw {
		return r.show(ctx, true)
	}
	return nil
}
