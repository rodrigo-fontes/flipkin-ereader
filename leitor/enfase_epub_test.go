package main

import (
	"bytes"
	"testing"
)

func TestEPUBInlineEmphasisPreservesReadingCoordinates(t *testing.T) {
	emphasized, err := readChapter("um.xhtml", []byte("<html><body><p> O <em>livro <strong>é</strong></em> excelente.</p></body></html>"), false)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := readChapter("um.xhtml", []byte("<html><body><p> O livro é excelente.</p></body></html>"), false)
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
		return paintPage(style, labels, book, pages, 0, false, style.book, defaultReadingOptions, 0, anchor{}, 0, false, readingFooterStatus{}).Pix
	}
	if bytes.Equal(paint(withStyle, formatted), paint(withoutStyle, regular)) {
		t.Fatal("negrito e itálico precisam aparecer no raster")
	}
}
