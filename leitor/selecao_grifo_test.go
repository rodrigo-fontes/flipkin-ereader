package main

import (
	"context"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestToqueLongoAmpliaSalvaERemoveGrifoLocal(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "O Sr. André chegou. Café na mesa! Depois saíram."
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	book := &book{key: "amostra", length: len(paragraph), chapters: []chapter{section}}
	r := reader{data: t.TempDir(), style: style, labels: translations["pt"], reading: true, panel: &testDisplay{}}
	r.useBookPages(filepath.Join(r.data, "amostra.epub"), book, paginate(book, style))
	ctx := context.Background()
	row := r.pages[0].lines[0]
	left, spacing, stretch, gaps := readingLineLayout(style.book, row, defaultReadingOptions, 0)
	x := highlightLineX(style.book, row.text, strings.Index(row.text, "Café"), left, spacing, stretch, gaps)
	point := image.Pt(x+4, row.y-5)
	if handled, err := r.holdReading(ctx, point, point, 100*time.Millisecond, false); handled || err != nil || r.settings != settingsClosed {
		t.Fatal("o toque comum deve continuar disponível para virar a página")
	}
	if handled, err := r.holdReading(ctx, point, point.Add(image.Pt(80, 0)), time.Second, true); handled || err != nil {
		t.Fatal("arrastar não deve selecionar texto")
	}
	if handled, err := r.holdReading(ctx, point, point, time.Second, false); !handled || err != nil || r.settings != settingsHighlight {
		t.Fatalf("toque longo não abriu a seleção: consumido=%t erro=%v", handled, err)
	}
	rangeBefore := r.highlightDraft.value
	if got := paragraph[rangeBefore.Start.Byte:rangeBefore.End.Byte]; got != "Café na mesa!" {
		t.Fatalf("seleção inicial = %q", got)
	}
	if _, err := r.touch(ctx, highlightExtend.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	if got := r.highlightDraft.value.End.Byte; got != len(paragraph) {
		t.Fatalf("a expansão deve incluir apenas a próxima frase, final=%d", got)
	}
	if _, err := r.touch(ctx, highlightSave.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	saved, err := loadHighlights(r.data, book)
	if err != nil || len(saved) != 1 || saved[0].End.Byte != len(paragraph) || r.settings != settingsClosed || r.saved != -1 {
		t.Fatalf("grifo não foi salvo independentemente da posição: %v, %v, página salva=%d", saved, err, r.saved)
	}

	if handled, err := r.holdReading(ctx, point, point, time.Second, false); !handled || err != nil || !r.highlightDraft.existing {
		t.Fatal("o toque longo sobre o grifo precisa oferecer remoção")
	}
	if _, err := r.touch(ctx, highlightSave.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	saved, err = loadHighlights(r.data, book)
	if err != nil || len(saved) != 0 || r.settings != settingsClosed {
		t.Fatalf("o grifo salvo não foi removido: %v, %v", saved, err)
	}
}

func TestFraseMantemAbreviacaoEPontuacaoEExpansaoRespeita280(t *testing.T) {
	const first = "«O Sr. André trouxe 2.5 litros.»"
	const second = "Segunda frase."
	long := strings.Repeat("á", 260) + "."
	section := chapter{href: "cap.xhtml", paragraphs: []string{first, second + " " + long}}
	at := anchor{section.href, 0, strings.Index(first, "André")}
	h := sentenceAt(section, at)
	if h.Start.Byte != 0 || h.End.Byte != len(first) {
		t.Fatalf("abreviação ou pontuação terminou a frase cedo: %v", h)
	}
	extended, ok := extendHighlight(section, h)
	if !ok || extended.End.Paragraph != 1 || extended.End.Byte != len(second) {
		t.Fatalf("a seleção deve avançar para a próxima frase do EPUB: %v", extended)
	}
	if utf8.RuneCountInString(first+" "+second+" "+long) <= highlightMaxChars {
		t.Fatal("o exemplo deveria exceder o limite")
	}
	if _, ok := extendHighlight(section, extended); ok {
		t.Fatal("não deve ampliar a seleção para mais de 280 caracteres")
	}
}
