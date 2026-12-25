package main

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDicionarioConsultaPalavraAcentuadaERetornaAoGrifo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	dir := t.TempDir()
	data := filepath.Join(dir, "posicoes")
	dict := filepath.Join(dir, "dicionarios")
	if err := os.Mkdir(dict, 0700); err != nil {
		t.Fatal(err)
	}
	// The dictionary uses a decomposed accent and repeated entries.
	if err := os.WriteFile(filepath.Join(dict, "pt.tsv"), []byte("\ufeffcafe\u0301\tBebida preparada com sementes torradas.\ncafe\tOutra palavra.\nCAFÉ\tLugar onde se serve essa bebida.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const paragraph = "O café chegou quente."
	section := chapter{href: "cap.xhtml", language: "pt-BR", paragraphs: []string{paragraph}}
	b := &book{key: "amostra", language: "en", length: len(paragraph), chapters: []chapter{section}}
	r := reader{data: data, style: style, labels: translations["pt"], reading: true, panel: &testDisplay{}, language: "es"}
	r.useBookPages("amostra.epub", b, paginate(b, style))
	row := r.pages[0].lines[0]
	left, spacing, stretch, gaps := readingLineLayout(style.book, row, defaultReadingOptions, 0)
	x := highlightLineX(style.book, row.text, strings.Index(row.text, "café"), left, spacing, stretch, gaps)
	point := image.Pt(x+4, row.y-5)
	if handled, err := releaseReading(ctx, &r, point, point, time.Second); !handled || err != nil {
		t.Fatalf("não selecionou a palavra: %t, %v", handled, err)
	}
	selection := r.highlightDraft
	if selection.word != "café" {
		t.Fatalf("consulta pegou %q em vez da palavra tocada", selection.word)
	}
	if _, err := r.touch(ctx, highlightDictionary.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	want := []string{"Bebida preparada com sementes torradas.", "", "Lugar onde se serve essa bebida."}
	if r.settings != settingsDictionary || !slices.Equal(r.dictionary.lines, want) || r.dictionary.notice != "" {
		t.Fatalf("definições erradas: %v, %q", r.dictionary.lines, r.dictionary.notice)
	}
	card := r.dictionary.card
	if card.Empty() || point.In(card) {
		t.Fatalf("o cartão deve aparecer sem cobrir a palavra consultada: %v", card)
	}
	base, overlay := r.readingCanvas(false), r.dictionaryCanvas()
	for y := bodyArea.Min.Y; y < readingFooterTop; y++ {
		for x := bodyArea.Min.X; x < bodyArea.Max.X; x++ {
			if !image.Pt(x, y).In(card) && base.GrayAt(x, y) != overlay.GrayAt(x, y) {
				t.Fatalf("o dicionário alterou a página fora do cartão em %d,%d", x, y)
			}
		}
	}
	if _, err := r.touch(ctx, dictionaryCardClose(card).Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsHighlight || r.highlightDraft != selection || r.current != 0 {
		t.Fatal("voltar do dicionário deve restaurar a seleção original")
	}
}

func TestDicionarioSemArquivoEMensagemDeInstalacao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, lang := range []string{"pt", "en", "es"} {
		r := reader{
			data: filepath.Join(t.TempDir(), "posicoes"), style: style, labels: translations[lang], language: lang,
			reading: true,
			book:    &book{chapters: []chapter{{href: "cap.xhtml", language: lang, paragraphs: []string{"Livro."}}}},
			pages:   []page{{}},
			settings: settingsHighlight,
			highlightDraft: highlightSelection{
				word:  "livro",
				value: readingHighlight{Start: anchor{"cap.xhtml", 0, 0}, End: anchor{"cap.xhtml", 0, 5}},
			},
			panel: &testDisplay{},
		}
		if r.hasInstalledDictionary() || !r.canOpenDictionary() {
			t.Fatalf("%s: estado incorreto antes da abertura", lang)
		}
		if _, err := r.touch(ctx, highlightDictionary.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		wantFile := filepath.Join("dicionarios", lang+".tsv")
		if r.settings != settingsDictionary || !strings.Contains(r.dictionary.notice, wantFile) {
			t.Fatalf("%s: mensagem de instalação ausente pelo toque: estado=%v aviso=%q", lang, r.settings, r.dictionary.notice)
		}
		lines := clippedLines(style.detail, r.dictionary.notice, r.dictionary.card.Dx()-2*dictionaryCardPadding)
		if len(lines) == 0 || strings.HasSuffix(lines[len(lines)-1], "…") {
			t.Fatalf("%s: orientação cortada no cartão: %v", lang, lines)
		}
	}
}

func TestCartaoDeDicionarioCumpreAlvosMinimosSemSobreposicao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		style: style, labels: translations["pt"], reading: true,
		book:  &book{chapters: []chapter{{href: "cap.xhtml", paragraphs: []string{"Texto de exemplo."}}}},
		pages: []page{{}},
	}
	card := r.dictionaryCardArea()
	inner := card.Inset(14)
	closeBtn := dictionaryCardClose(card)
	prevBtn := dictionaryCardPrevious(card)
	nextBtn := dictionaryCardNext(card)
	for name, area := range map[string]image.Rectangle{"fechar": closeBtn, "anterior": prevBtn, "próximo": nextBtn} {
		if area.Dx() < 106 || area.Dy() < 106 || !area.In(inner) {
			t.Fatalf("alvo %s fora do mínimo ou da moldura: %v (moldura %v)", name, area, inner)
		}
	}
	if closeBtn.Overlaps(prevBtn) || closeBtn.Overlaps(nextBtn) || prevBtn.Overlaps(nextBtn) {
		t.Fatalf("botões do cartão sobrepostos: fechar=%v anterior=%v próximo=%v", closeBtn, prevBtn, nextBtn)
	}
	lastLineBottom := card.Min.Y + 169 + 53*(dictionaryCardLines-1) + style.detail.Metrics().Descent.Ceil()
	if prevBtn.Min.Y <= lastLineBottom {
		t.Fatalf("paginação invade a última linha do cartão: linha=%d botão=%d", lastLineBottom, prevBtn.Min.Y)
	}
}

func TestDicionarioCancelaConsultaSemReabrirTela(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	r := reader{
		data: filepath.Join(t.TempDir(), "posicoes"), style: style, labels: translations["pt"], reading: true,
		book: &book{chapters: []chapter{{href: "cap.xhtml", language: "pt", paragraphs: []string{"Livro."}}}}, pages: []page{{}},
		highlightDraft: highlightSelection{word: "livro", value: readingHighlight{
			Start: anchor{"cap.xhtml", 0, 0}, End: anchor{"cap.xhtml", 0, 6},
		}}, panel: panel,
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := r.openDictionary(ctx); err != nil {
		t.Fatal(err)
	}
	pending := r.dictionaryWork
	if pending == nil {
		t.Fatal("o Oasis deve consultar em segundo plano")
	}
	if err := r.touchDictionary(ctx, image.Pt(0, 0)); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-pending:
		if err := r.finishDictionary(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("a consulta não terminou")
	}
	if r.settings != settingsHighlight || r.dictionaryWork != nil || len(panel.renders) != 2 {
		t.Fatalf("a consulta cancelada redesenhou a tela: %d quadros", len(panel.renders))
	}
}

func TestDicionarioReutilizaMaisDeUmaBaseDoIdiomaDoEPUB(t *testing.T) {
	dict := t.TempDir()
	if err := os.Mkdir(filepath.Join(dict, "ja"), 0700); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"ja.tsv":         "山\tmontanha\n",
		"ja/segundo.tsv": "山\tmontanha\n山\tmonte\n",
		"pt.tsv":         "山\tnão deve misturar idiomas\n",
	} {
		if err := os.WriteFile(filepath.Join(dict, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	languages := dictionaryLanguages(chapter{language: "ja-JP"}, &book{language: "pt"}, "en")
	got, err := findDictionaryDefinitions(context.Background(), dict, languages, "山")
	if err != nil || !slices.Equal(got, []string{"montanha", "monte"}) {
		t.Fatalf("bases selecionadas incorretamente: %v (%v)", got, err)
	}
}
