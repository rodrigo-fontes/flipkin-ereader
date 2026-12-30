package main

import (
	"bytes"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestGrifoLocalSobreviveARetomadaEMudancaDaFonte(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Primeira frase. Café, ação e açúcar. Última frase."
	b := &book{key: "livro-1", length: len(paragraph), chapters: []chapter{{href: "cap.xhtml", paragraphs: []string{paragraph}}}}
	data := t.TempDir()
	r := &reader{data: data, style: style, labels: translations["pt"], reading: true}
	r.useBookPages("livro.epub", b, paginate(b, style))
	h := readingHighlight{Start: anchor{"cap.xhtml", 0, strings.Index(paragraph, "Café")}, End: anchor{"cap.xhtml", 0, strings.Index(paragraph, " Última")}}
	if err := storeAnchor(r.position, r.pages[0].start); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := r.setHighlight(h, true); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(r.highlights, []readingHighlight{h}) {
		t.Fatalf("grifo local duplicado: %v", r.highlights)
	}
	before := r.readingCanvas(false)
	if err := r.setHighlight(h, false); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before.Pix, r.readingCanvas(false).Pix) {
		t.Fatal("remover o grifo deve retirar a marca da página")
	}
	if err := r.setHighlight(h, true); err != nil {
		t.Fatal(err)
	}

	reopened := &reader{data: data, style: style, labels: translations["pt"], reading: true}
	options := readingOptions{Size: 74, Align: alignRight}
	if err := reopened.applyReadingOptions(options); err != nil {
		t.Fatal(err)
	}
	reopened.useBookPages("renomeado.epub", b, paginateWithOptions(b, style, reopened.layoutFace(), options))
	if !slices.Equal(reopened.highlights, []readingHighlight{h}) || reopened.saved != 0 {
		t.Fatalf("novo layout perdeu grifo ou posição: grifos=%v posição=%d", reopened.highlights, reopened.saved)
	}
	page := reopened.readingCanvas(false)
	if err := reopened.setHighlight(h, false); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(page.Pix, reopened.readingCanvas(false).Pix) {
		t.Fatal("a marca também deve aparecer depois da repaginação")
	}
	other := *b
	other.key = "livro-2"
	reopened.useBookPages("outro.epub", &other, paginate(&other, style))
	if len(reopened.highlights) != 0 {
		t.Fatal("o outro livro recebeu grifos que não lhe pertencem")
	}
}

func TestGrifoUsaCoordenadasDoEPUBSemAlterarTexto(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Antes ca\u00adfé depois"
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	row := line{text: "Antes café depois", at: anchor{"cap.xhtml", 0, 0}, sourceEnd: len(paragraph), y: 275}
	start, end := strings.Index(paragraph, "ca"), strings.Index(paragraph, " depois")
	b := &book{chapters: []chapter{section}}
	h := readingHighlight{Start: anchor{section.href, 0, start}, End: anchor{section.href, 0, end}}
	invalid := h
	invalid.End.Byte--
	if !h.validFor(b) || invalid.validFor(b) {
		t.Fatal("o intervalo deve respeitar os limites dos caracteres UTF-8")
	}
	if tail := (readingHighlight{Start: h.Start, End: anchor{section.href, 0, len(paragraph)}}); !tail.validFor(b) {
		t.Fatal("o intervalo pode incluir a última letra do parágrafo")
	}

	for _, align := range []int{alignLeft, alignRight, alignJustified} {
		options := defaultReadingOptions
		options.Align = align
		canvas := blank()
		paintLineHighlights(canvas, style.book, options, 0, row, section, readingMarks{highlights: []readingHighlight{h}})
		left, spacing, stretch, gaps := readingLineLayout(style.book, row, options, 0)
		x1 := highlightLineX(style.book, row.text, strings.Index(row.text, "café"), left, spacing, stretch, gaps)
		x2 := highlightLineX(style.book, row.text, strings.Index(row.text, " depois"), left, spacing, stretch, gaps)
		if canvas.GrayAt(x1-1, row.y).Y != 255 || canvas.GrayAt(x1, row.y).Y != 204 ||
			canvas.GrayAt(x2-1, row.y).Y != 204 || canvas.GrayAt(x2, row.y).Y != 255 {
			t.Fatalf("limites imprecisos no alinhamento %d: (%d,%d)", align, x1, x2)
		}
	}
}

func TestSublinhadoDeNotaSoPintaNaContaDona(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Antes café depois"
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	row := line{text: paragraph, at: anchor{"cap.xhtml", 0, 0}, sourceEnd: len(paragraph), y: 275}
	start, end := strings.Index(paragraph, "café"), strings.Index(paragraph, " depois")
	note := readingNote{ID: "da-conta-a", Text: "só dela",
		Range: readingHighlight{Start: anchor{section.href, 0, start}, End: anchor{section.href, 0, end}},
		Sync:  &readingNoteSync{Account: "c_1234567890abcdef"}}
	paint := func(marks readingMarks) *image.Gray {
		canvas := blank()
		paintLineHighlights(canvas, style.book, defaultReadingOptions, 0, row, section, marks)
		return canvas
	}
	empty := paint(readingMarks{})
	owner := paint(readingMarks{notes: []readingNote{note}, account: "c_1234567890abcdef"})
	if string(owner.Pix) == string(empty.Pix) {
		t.Fatal("o sublinhado da nota não pintou para a conta dona")
	}
	for name, account := range map[string]string{"outra conta": "c_234567890abcdef1", "sem conta": ""} {
		stranger := paint(readingMarks{notes: []readingNote{note}, account: account})
		if string(stranger.Pix) != string(empty.Pix) {
			t.Fatalf("o sublinhado da nota pintou para %s", name)
		}
	}
	local := readingNote{ID: "so-no-reader", Text: "de todos", Range: note.Range}
	for name, account := range map[string]string{"outra conta": "c_234567890abcdef1", "sem conta": ""} {
		shared := paint(readingMarks{notes: []readingNote{local}, account: account})
		if string(shared.Pix) == string(empty.Pix) {
			t.Fatalf("a nota só do Reader não pintou para %s", name)
		}
	}
}

func TestGrifoComArquivoCorrompidoNaoSobrescreve(t *testing.T) {
	b := &book{key: "livro", chapters: []chapter{{href: "cap.xhtml", paragraphs: []string{"Texto."}}}}
	r := &reader{book: b, data: t.TempDir()}
	h := readingHighlight{Start: anchor{"cap.xhtml", 0, 0}, End: anchor{"cap.xhtml", 0, 6}}
	if err := r.setHighlight(h, true); err != nil {
		t.Fatal(err)
	}
	path := highlightsPath(r.data, b)
	invalid := []byte("{")
	if err := os.WriteFile(path, invalid, 0600); err != nil {
		t.Fatal(err)
	}
	if err := r.setHighlight(h, false); err == nil {
		t.Fatal("um erro de leitura não pode virar um arquivo vazio")
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, invalid) {
		t.Fatalf("arquivo anterior sobrescrito: %q, %v", got, err)
	}
}
