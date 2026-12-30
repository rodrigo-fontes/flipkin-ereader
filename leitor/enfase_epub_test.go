package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"golang.org/x/image/math/fixed"
)

func TestEPUBInlineEmphasisPreservesReadingCoordinates(t *testing.T) {
	emphasized, err := readChapter("um.xhtml", []byte("<html><body><p> O <em>livro <strong>é</strong></em> excelente.</p></body></html>"), false, false)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := readChapter("um.xhtml", []byte("<html><body><p> O livro é excelente.</p></body></html>"), false, false)
	if err != nil {
		t.Fatal(err)
	}
	if emphasized.paragraphs[0] != plain.paragraphs[0] || len(emphasized.emphasis[0]) != 2 {
		t.Fatalf("texto %q, ênfase %v", emphasized.paragraphs[0], emphasized.emphasis[0])
	}
	spans := emphasized.emphasis[0]
	if spans[0].start != len("O ") || spans[1].start != len("O livro ") ||
		spans[1].style != emBold|emItalic {
		t.Fatalf("coordenadas da ênfase: %v", spans)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	makeBook := func(ch chapter) *book {
		return &book{chapters: []chapter{ch}, length: len(ch.paragraphs[0])}
	}
	withStyle, withoutStyle := makeBook(emphasized), makeBook(plain)
	formatted := paginate(withStyle, style)
	regular := paginate(withoutStyle, style)
	if formatted[0].start != regular[0].start {
		t.Fatalf("âncoras incompatíveis: %v e %v", formatted[0].start, regular[0].start)
	}
	labels := translations["pt"]
	paint := func(book *book, pages []page) []byte {
		return paintPage(style, labels, book, pages, 0, false, style.book, defaultReadingOptions, 0, anchor{}, 0, false, "", false, readingMarks{}).Pix
	}
	if bytes.Equal(paint(withStyle, formatted), paint(withoutStyle, regular)) {
		t.Fatal("negrito e itálico precisam aparecer no raster")
	}
}

func TestPreviaDeComposicaoPreservaEnfaseAposAncora(t *testing.T) {
	styled, err := readChapter("um.xhtml", []byte("<html><body><p>Antes. Um título em <em>itálico e <strong>negrito</strong></em> continua no mesmo trecho.</p></body></html>"), false, false)
	if err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	start := len("Antes. ")
	text := styled.paragraphs[0][start:]
	rows := composeParagraph(style.book, text, 1000, 0, 0, paragraphFormat{base: start}, styled.emphasis[0], true)
	if len(rows) == 0 || len(rows[0].emphasis) == 0 || rows[0].emphasis[0].start != len("Um título em ") {
		t.Fatalf("o trecho destacado precisa permanecer na posição relativa à âncora: %v", rows)
	}
	plain := styled
	plain.emphasis = nil
	render := func(ch chapter) []byte {
		book := &book{chapters: []chapter{ch}, length: len(ch.paragraphs[0])}
		r := reader{book: book, style: style, labels: translations["pt"], readingOptions: defaultReadingOptions}
		r.pages = paginate(book, style)
		r.viewAnchor = anchor{Chapter: ch.href, Byte: len("Antes. ")}
		options := defaultReadingOptions
		options.Size += 4
		face, stroke, release, err := options.openFace(style)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		r.typographyDraft = &typographyDraft{options: options, face: face, stroke: stroke}
		return r.typographyPreview().Pix
	}
	if bytes.Equal(render(styled), render(plain)) {
		t.Fatal("a prévia de uma tipografia nova deve manter a ênfase EPUB depois da âncora")
	}
}

func TestCharisUsaMascaraDoItalicoOriginal(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, intensity := range []int{0, 3} {
		profile := defaultReaderProfile
		profile.Intensity = intensity
		face, stroke, closeFace, err := profile.openFace(style)
		if err != nil {
			t.Fatal(err)
		}
		defer closeFace()
		italic := face.(readingFallback).italic
		if italic == nil {
			t.Fatalf("itálico ausente para intensidade %d", intensity)
		}
		area := image.Rect(0, 0, 120, 100)
		got, want := image.NewGray(area), image.NewGray(area)
		shade := color.Gray{255}
		row := line{text: "f", y: 70, emphasis: []emphasisSpan{{0, 1, emItalic}}}
		writeEmphasizedLine(got, face, 30, row, stroke, 0, 0, 0, shade)
		regularAdvance, _ := face.GlyphAdvance('f')
		italicAdvance, _ := italic.GlyphAdvance('f')
		dot := fixed.Point26_6{X: fixed.I(30) + (regularAdvance-italicAdvance)/2, Y: fixed.I(row.y)}
		bounds, mask, maskPoint, _, ok := italic.Glyph(dot, 'f')
		if !ok || bounds.Empty() {
			t.Fatal("glifo de referência ausente")
		}
		draw.DrawMask(want, bounds, image.NewUniform(shade), image.Point{}, mask, maskPoint, draw.Over)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("máscara divergente na intensidade %d", intensity)
		}
	}
}
