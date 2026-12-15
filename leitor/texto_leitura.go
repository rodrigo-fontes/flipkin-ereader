package main

import (
	"context"
	"embed"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Open-font releases and static regular/bold instances are embedded at build time.
//
//go:embed recursos/fontes/*.ttf recursos/fontes/*.otf
var readingFonts embed.FS

type readingOptions struct {
	Family    int `json:"fonte"`
	Size      int `json:"tamanho"`
	Intensity int `json:"intensidade"`
	Align     int `json:"alinhamento"`
	Spacing   int `json:"entrelinha"`
	Margins   int `json:"margens"`
}

type readingFont struct {
	name, regular, bold string
}

var bookFaces = []readingFont{
	{"Inter", "", ""},
	{"Literata", "literata.ttf", "literata-bold.ttf"},
	{"Source Serif 4", "sourceserif4.ttf", "sourceserif4-bold.ttf"},
	{"Charis SIL", "charis-regular.ttf", "charis-bold.ttf"},
	{"EB Garamond", "ebgaramond.ttf", "ebgaramond-bold.ttf"},
	{"Atkinson Hyperlegible Next", "atkinsonhyperlegiblenext.ttf", "atkinsonhyperlegiblenext-bold.ttf"},
	{"Lexend", "lexend.ttf", "lexend-bold.ttf"},
	{"OpenDyslexic", "opendyslexic-regular.otf", "opendyslexic-bold.otf"},
	{"Bitter", "bitter.ttf", "bitter-bold.ttf"},
}

var bookSizes = []int{34, 37, 40, 44, 48, 53, 59, 66, 74, 84, 96, 110}
var defaultReadingOptions = readingOptions{Size: 44, Spacing: 1, Margins: 1}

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
	return p
}

func (p readingOptions) margin() int {
	return [...]int{65, 94, 144}[p.normalized().Margins]
}

func (p readingOptions) lineSpacing() int {
	p = p.normalized()
	return (p.Size*[...]int{55, 63, 73}[p.Spacing] + 22) / 44
}

func (p readingOptions) openFace(style *typography) (font.Face, int, func(), error) {
	p = p.normalized()
	entry := bookFaces[p.Family]
	if p.Family == 0 && p.Size == 44 && p.Intensity < 3 {
		return style.book, p.Intensity, func() {}, nil
	}
	intensity := p.Intensity
	filename := entry.regular
	files := readingFonts
	if p.Family == 0 {
		files = resources
		filename = "Inter-Regular.ttf"
		if intensity >= 3 {
			filename = "Inter-Bold.ttf"
			intensity -= 3
		}
	} else {
		if entry.bold != "" && intensity >= 3 {
			filename = entry.bold
			intensity -= 3
		}
		filename = "fontes/" + filename
	}
	data, err := files.ReadFile("recursos/" + filename)
	if err != nil {
		return nil, 0, nil, err
	}
	parsed, err := opentype.Parse(data)
	if err != nil {
		return nil, 0, nil, err
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(p.Size), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, 0, nil, err
	}
	// Missing characters retain the same fallback in measuring and painting.
	fallback, err := opentype.NewFace(style.bookFont, &opentype.FaceOptions{Size: float64(p.Size), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		_ = face.Close()
		return nil, 0, nil, err
	}
	return readingFallback{face, fallback}, intensity, func() { _ = face.Close(); _ = fallback.Close() }, nil
}

type readingFallback struct {
	font.Face
	fallback font.Face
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
	if options == r.readingOptions {
		return nil
	}
	face, intensity, closeFace, err := options.openFace(r.style)
	if err != nil {
		return err
	}
	at := r.activeAnchor()
	oldSaved := r.saved >= 0
	if r.closeBookFace != nil {
		r.closeBookFace()
	}
	r.bookFace, r.bookStroke, r.closeBookFace = face, intensity, closeFace
	r.readingOptions = options
	if r.book == nil {
		return nil
	}
	r.pages = paginateWithOptions(r.book, r.style, face, options)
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
	return nil
}

func writeReadingLine(canvas *image.Gray, face font.Face, line line, options readingOptions, stroke int, shade color.Gray) {
	left := options.margin()
	maxWidth := width - 2*left - stroke
	textWidth := measure(face, line.text)
	if options.Align == alignRight {
		left += max(maxWidth-textWidth, 0)
	}
	gaps := strings.Count(line.text, " ")
	extra := 0
	if options.Align == alignJustified && !line.lastInParagraph && gaps > 0 {
		extra = (maxWidth - textWidth) / gaps
	}
	if extra > 0 && extra <= options.Size*3/10 {
		x := left
		words := strings.Split(line.text, " ")
		for i, word := range words {
			// Include the normal spacing in each run and spread the rounding
			// remainder so the last word reaches the right margin.
			writeReadingRun(canvas, face, x+i*(maxWidth-textWidth)/gaps, line.y, word, stroke, shade)
			x += measure(face, word+" ")
		}
		return
	}
	writeReadingRun(canvas, face, left, line.y, line.text, stroke, shade)
}

func writeReadingRun(canvas *image.Gray, face font.Face, x, y int, text string, stroke int, shade color.Gray) {
	for offset := 0; offset <= stroke; offset++ {
		write(canvas, face, x+offset, y, text, shade)
	}
}

func (r *reader) changeReadingOptions(ctx context.Context, options readingOptions) error {
	r.settingsNotice = ""
	if err := r.applyReadingOptions(options); err != nil {
		r.settingsNotice = r.labels.readingControls.failed
	}
	return r.show(ctx, false)
}

func (r *reader) startTypography(ctx context.Context) error {
	r.savedReadingOptions = r.readingOptions.normalized()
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
	return r.show(ctx, false)
}

func (r *reader) finishTypography(ctx context.Context, save bool) error {
	if save {
		prefs := loadWingPreferences(r.data)
		prefs.Reading = r.readingOptions.normalized()
		if err := saveWingPreferences(r.data, prefs); err != nil {
			r.settingsNotice = r.labels.readingControls.failed
			return r.show(ctx, false)
		}
	} else if err := r.applyReadingOptions(r.savedReadingOptions); err != nil {
		return fmt.Errorf("restaurar tipografia: %w", err)
	}
	r.settings, r.settingsNotice = settingsClosed, ""
	return r.show(ctx, false)
}
