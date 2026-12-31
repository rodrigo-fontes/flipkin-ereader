package main

import (
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// End is exclusive. Coordinates refer to the EPUB's normalized text, not a page.
type readingHighlight struct {
	Start anchor `json:"inicio"`
	End   anchor `json:"fim"`
}

func (h readingHighlight) validFor(b *book) bool {
	if h.Start.Chapter != h.End.Chapter ||
		h.Start.Paragraph > h.End.Paragraph ||
		h.Start.Paragraph == h.End.Paragraph && h.Start.Byte >= h.End.Byte {
		return false
	}
	for _, c := range b.chapters {
		if !c.containsAnchor(h.Start) {
			continue
		}
		if h.End.Paragraph >= len(c.paragraphs) || h.End.Byte < 0 {
			return false
		}
		text := c.paragraphs[h.End.Paragraph]
		return h.End.Byte == len(text) || h.End.Byte < len(text) && utf8.RuneStart(text[h.End.Byte])
	}
	return false
}

func highlightsPath(data string, b *book) string {
	return filepath.Join(data, "grifos", b.key+".json")
}

func loadHighlights(data string, b *book) ([]readingHighlight, error) {
	raw, err := os.ReadFile(highlightsPath(data, b))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var highlights []readingHighlight
	if err := json.Unmarshal(raw, &highlights); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(highlights, func(h readingHighlight) bool { return !h.validFor(b) }), nil
}

func (r *reader) setHighlight(highlight readingHighlight, enabled bool) error {
	if r.book == nil || !highlight.validFor(r.book) {
		return errors.New("intervalo de grifo inválido")
	}
	highlights, err := loadHighlights(r.data, r.book)
	if err != nil {
		return err
	}
	if !enabled {
		if err := r.removeReadingCitation(highlight); err != nil {
			return err
		}
	}
	index := slices.Index(highlights, highlight)
	switch {
	case enabled && index < 0:
		highlights = append(highlights, highlight)
	case !enabled && index >= 0:
		highlights = slices.Delete(highlights, index, index+1)
	default:
		r.highlights = highlights
		return nil
	}
	path := highlightsPath(r.data, r.book)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if err := writeAtomic(filepath.Dir(path), path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(highlights)
	}); err != nil {
		return err
	}
	r.highlights = highlights
	return nil
}

type readingMarks struct {
	highlights []readingHighlight
	notes      []readingNote
	selection  readingHighlight
	account    string
}

func paintLineHighlights(canvas *image.Gray, face font.Face, options readingOptions, stroke int, row line, section chapter, marks readingMarks) {
	paint := func(h readingHighlight, underline bool, shade color.Gray) {
		if h.Start.Chapter != row.at.Chapter || row.at.Paragraph < h.Start.Paragraph || row.at.Paragraph > h.End.Paragraph {
			return
		}
		start, end := row.at.Byte, row.sourceEnd
		if row.at.Paragraph == h.Start.Paragraph {
			start = max(start, h.Start.Byte)
		}
		if row.at.Paragraph == h.End.Paragraph {
			end = min(end, h.End.Byte)
		}
		if start >= end {
			return
		}
		paragraph := section.paragraphs[row.at.Paragraph]
		left, spacing, stretch, gaps := readingLineLayout(face, row, options, stroke)
		x1 := highlightLineX(face, row.text, textByteAt(row, paragraph, start), left, spacing, stretch, gaps)
		x2 := highlightLineX(face, row.text, textByteAt(row, paragraph, end), left, spacing, stretch, gaps)
		if x2 > x1 {
			metrics := face.Metrics()
			area := image.Rect(x1, row.y-metrics.Ascent.Ceil(), x2+stroke, row.y+metrics.Descent.Ceil())
			if underline {
				area.Min.Y = area.Max.Y - 3
			}
			rect(canvas, area.Intersect(options.geometry().body()), shade)
		}
	}
	for _, highlight := range marks.highlights {
		paint(highlight, false, color.Gray{Y: 204})
	}
	if marks.selection.Start.Chapter != "" {
		paint(marks.selection, false, color.Gray{Y: 168})
	}
	for _, note := range marks.notes {
		if note.visibleFor(marks.account) && !note.Citation {
			paint(note.Range, true, muted)
		}
	}
}

func textByteAt(row line, source string, at int) int {
	if at == row.sourceEnd {
		return len(row.text)
	}
	prefix := source[row.at.Byte:at]
	return len(strings.ReplaceAll(prefix, "\u00ad", ""))
}

func highlightLineX(face font.Face, text string, at, left int, spacing, stretch fixed.Int26_6, gaps int) int {
	prefix := text[:at]
	spaces := fixed.Int26_6(strings.Count(prefix, " "))
	x := fixed.I(left) + font.MeasureString(face, prefix) + spaces*spacing
	if at > 0 && at < len(text) {
		previous, _ := utf8.DecodeLastRuneInString(prefix)
		next, _ := utf8.DecodeRuneInString(text[at:])
		x += face.Kern(previous, next)
	}
	if gaps > 0 {
		x += stretch * spaces / fixed.Int26_6(gaps)
	}
	return x.Round()
}
