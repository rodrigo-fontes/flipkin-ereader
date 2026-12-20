package main

import (
	"encoding/xml"
	"image"
	"image/color"
	"image/draw"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type emphasis uint8

const (
	emBold emphasis = 1 << iota
	emItalic
)

type emphasisSpan struct {
	start, end int
	style      emphasis
}

func addEmphasis(spans []emphasisSpan, start, end int, style emphasis) []emphasisSpan {
	if style == 0 || start == end {
		return spans
	}
	if i := len(spans) - 1; i >= 0 && spans[i].end == start && spans[i].style == style {
		spans[i].end = end
		return spans
	}
	return append(spans, emphasisSpan{start, end, style})
}

func emphasisAt(spans []emphasisSpan, offset int) (emphasis, []emphasisSpan) {
	for len(spans) > 0 && spans[0].end <= offset {
		spans = spans[1:]
	}
	if len(spans) > 0 && spans[0].start <= offset {
		return spans[0].style, spans
	}
	return 0, spans
}

func elementEmphasis(token xml.StartElement) emphasis {
	var result emphasis
	switch token.Name.Local {
	case "b", "strong":
		result |= emBold
	case "i", "em":
		result |= emItalic
	}
	for _, attr := range token.Attr {
		if attr.Name.Local != "style" {
			continue
		}
		for _, item := range strings.Split(strings.ToLower(attr.Value), ";") {
			property, value, _ := strings.Cut(item, ":")
			switch strings.TrimSpace(property) {
			case "font-weight":
				switch strings.TrimSpace(value) {
				case "bold", "bolder", "600", "700", "800", "900":
					result |= emBold
				}
			case "font-style":
				switch strings.TrimSpace(value) {
				case "italic", "oblique":
					result |= emItalic
				}
			}
		}
	}
	return result
}

func composeParagraph(face font.Face, text string, limit, indent int, spaceDelta fixed.Int26_6, format paragraphFormat, spans []emphasisSpan, keepLines bool) []line {
	overhang := 0
	if len(spans) > 0 {
		overhang = 1
		for _, span := range spans {
			if span.style&emItalic != 0 {
				overhang += (face.Metrics().Ascent.Ceil() + face.Metrics().Descent.Ceil()) / 5
				break
			}
		}
	}
	rows := wrapParagraph(face, text, limit-overhang, indent, spaceDelta, format)
	if !keepLines || len(spans) == 0 {
		return rows
	}
	for i := range rows {
		start, end := rows[i].at.Byte, len(text)
		if i+1 < len(rows) {
			end = rows[i+1].at.Byte
		}
		rows[i].emphasis = lineEmphasis(text[start:end], format.base+start, spans)
		rows[i].overhang = overhang
	}
	return rows
}

func lineEmphasis(text string, start int, source []emphasisSpan) []emphasisSpan {
	index := sort.Search(len(source), func(i int) bool { return source[i].end > start })
	if index == len(source) || source[index].start >= start+len(text) {
		return nil
	}
	source = source[index:]
	var result []emphasisSpan
	out := 0
	for offset, runeValue := range text {
		if runeValue == '\u00ad' {
			continue
		}
		style, rest := emphasisAt(source, start+offset)
		source = rest
		n := utf8.RuneLen(runeValue)
		result = addEmphasis(result, out, out+n, style)
		out += n
	}
	return result
}

func writeEmphasizedLine(canvas *image.Gray, face font.Face, left int, row line, stroke int, spacing, stretch fixed.Int26_6, gaps int, shade color.Gray) {
	x := fixed.I(left)
	y := fixed.I(row.y)
	var previous rune
	var gapIndex int
	spans := row.emphasis
	source := image.NewUniform(shade)
	descent := face.Metrics().Descent.Ceil()
	readingFace, _ := face.(readingFallback)
	for index, char := range row.text {
		if index != 0 {
			x += face.Kern(previous, char)
		}
		previous = char
		if char == ' ' {
			advance, _ := face.GlyphAdvance(char)
			x += advance + spacing
			gapIndex++
			continue
		}
		dot := fixed.Point26_6{X: x, Y: y}
		if gaps > 0 {
			dot.X += stretch * fixed.Int26_6(gapIndex) / fixed.Int26_6(gaps)
		}
		style, rest := emphasisAt(spans, index)
		spans = rest
		shear := style&emItalic != 0
		glyphFace := face
		var regularAdvance fixed.Int26_6
		nativeItalic := false
		if shear && readingFace.italic != nil {
			if italicAdvance, ok := readingFace.italic.GlyphAdvance(char); ok {
				// Keep the same advances used by pagination and text selection.
				regularAdvance, _ = face.GlyphAdvance(char)
				dot.X += (regularAdvance - italicAdvance) / 2
				glyphFace = readingFace.italic
				nativeItalic = true
				shear = false
			}
		}
		area, mask, maskPoint, advance, ok := glyphFace.Glyph(dot, char)
		if nativeItalic {
			advance = regularAdvance
		}
		x += advance
		if !ok || mask == nil || area.Empty() {
			continue
		}
		thickness := stroke
		if style&emBold != 0 {
			thickness++
		}
		for offset := 0; offset <= thickness; offset++ {
			if !shear {
				draw.DrawMask(canvas, area.Add(image.Pt(offset, 0)), source, image.Point{}, mask, maskPoint, draw.Over)
				continue
			}
			for py := area.Min.Y; py < area.Max.Y; py++ {
				shift := max(0, row.y+descent-py)/5 + offset
				lineArea := image.Rect(area.Min.X+shift, py, area.Max.X+shift, py+1)
				draw.DrawMask(canvas, lineArea, source, image.Point{}, mask, maskPoint.Add(image.Pt(0, py-area.Min.Y)), draw.Over)
			}
		}
	}
}
