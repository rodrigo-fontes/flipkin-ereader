package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestContextoSomentePalavraInteiraAntesDoToque(t *testing.T) {
	const paragraph = "José chegou. José revelou o segredo a José."
	volume := &book{chapters: []chapter{
		{href: "a", paragraphs: []string{"JOSÉ partiu.", "Jose, Josélia, José-Maria, José2."}},
		{href: "b", title: "Segredo", paragraphs: []string{"Nada.", paragraph, "José voltou."}},
		{href: "c", paragraphs: []string{"José apareceu."}},
	}}
	before := anchor{"b", 1, strings.Index(paragraph, "José")}
	got := earlierMentions(context.Background(), volume, 1, before, "José", "Trecho %d")
	want := []guideEntry{{"Trecho 2 · ¶ 2", "José chegou. "}, {"Trecho 1 · ¶ 1", "JOSÉ partiu."}}
	if !slices.Equal(got, want) {
		t.Fatalf("a consulta deve parar antes do toque: %#v", got)
	}
	if got := earlierMentions(context.Background(), volume, 0, anchor{"a", 0, 0}, "José", "Trecho %d"); len(got) != 0 {
		t.Fatalf("primeira ocorrência: %v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := earlierMentions(ctx, volume, 1, before, "José", "Trecho %d"); len(got) != 0 {
		t.Fatalf("consulta cancelada: %v", got)
	}
}

func TestContextoLimitaMençõesMaisRecentes(t *testing.T) {
	c := chapter{href: "a"}
	for i := 0; i < 25; i++ {
		c.paragraphs = append(c.paragraphs, fmt.Sprintf("Ana %d", i))
	}
	got := earlierMentions(context.Background(), &book{chapters: []chapter{c}}, 0, anchor{"a", 24, 0}, "Ana", "Trecho %d")
	if len(got) != guideLimit || got[0].text != "Ana 23" || got[guideLimit-1].text != "Ana 12" {
		t.Fatalf("ordem ou limite: %v", got)
	}
}

func TestGlossarioFonteVisivelDicionariosLocais(t *testing.T) {
	const paragraph = "desconhecido Café café maravilho\u00adso realidade"
	section := chapter{href: "cap", paragraphs: []string{paragraph, "outro"}}
	split := strings.Index(paragraph, "vilho")
	current := page{lines: []line{
		{at: anchor{"cap", 0, 3}, sourceEnd: split, text: "conhecido Café café mara-"},
		{at: anchor{"cap", 0, split}, sourceEnd: strings.Index(paragraph, "realidade") + 4, text: "vilhoso real-"},
	}}
	dir := t.TempDir()
	for name, contents := range map[string]string{
		"a.tsv": "\ufeffCAFÉ\tBebida\ncafe\tSem acento\nconhecido\tInício cortado\nreal\tFim cortado\noutro\tOutra página\n",
		"b.tsv": "maravilhoso\tExtraordinário\ncafé\tOutro sentido\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{filepath.Join(dir, "a.tsv"), filepath.Join(dir, "b.tsv")}
	got, err := pageGlossary(context.Background(), section, current, files)
	want := []guideEntry{{"maravilhoso", "Extraordinário"}, {"Café", "Bebida"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("glossário: %v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := pageGlossary(ctx, section, current, files); !errors.Is(err, context.Canceled) {
		t.Fatalf("consulta não cancelada: %v", err)
	}
}

func TestContextoVoltaAoMesmoGrifoSemMudarBuscaOuPaginas(t *testing.T) {
	oldFlag := readerFeatureContext
	readerFeatureContext = true
	t.Cleanup(func() { readerFeatureContext = oldFlag })
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Ana viu Ana. O segredo."
	c := chapter{href: "cap", language: "pt", paragraphs: []string{"Ana", "Ana", "Ana", "Ana", paragraph}}
	volume := &book{chapters: []chapter{c}, key: "teste", length: len(paragraph) + 16}
	root := t.TempDir()
	r := reader{data: filepath.Join(root, "posicoes"), style: style, labels: translations["pt"], reading: true, panel: &testDisplay{}}
	r.useBookPages("livro.epub", volume, paginate(volume, style))
	r.bookSearch = bookSearch{query: "Ana", page: 2, show: true}
	search, position := r.bookSearch, r.activeAnchor()
	r.highlights = []readingHighlight{{Start: anchor{"cap", 4, 0}, End: anchor{"cap", 4, len(paragraph)}}}
	row := r.pages[0].lines[4]
	left, spacing, stretch, gaps := readingLineLayout(style.book, row, defaultReadingOptions, 0)
	x := highlightLineX(style.book, row.text, strings.LastIndex(row.text, "Ana"), left, spacing, stretch, gaps)
	point := image.Pt(x+5, row.y-5)
	ctx := context.Background()
	if handled, err := releaseReading(ctx, &r, point, point, time.Second); err != nil || !handled {
		t.Fatalf("seleção: %t, %v", handled, err)
	}
	selection := r.highlightDraft
	if !selection.existing || selection.wordAt.Byte != strings.LastIndex(paragraph, "Ana") {
		t.Fatalf("palavra no grifo: %+v", selection)
	}
	tap := func(area image.Rectangle) {
		t.Helper()
		if _, err := r.touch(ctx, area.Min.Add(area.Size().Div(2))); err != nil {
			t.Fatal(err)
		}
	}
	tap(highlightContext)
	if r.dictionary.guide != guideMentions || len(r.dictionary.entries) != 5 || strings.Contains(r.dictionary.entries[0].text, "segredo") || r.canSaveVocabulary() {
		t.Fatalf("contexto inválido: %+v", r.dictionary)
	}
	if err := r.turn(ctx, 1); err != nil || r.dictionary.page != 1 {
		t.Fatalf("não avançou no contexto: %v", err)
	}
	tap(guideGlossaryTab)
	if r.dictionary.guide != guideGlossary || r.dictionary.page != 0 || !strings.Contains(r.dictionary.notice, "dicionarios/pt.tsv") {
		t.Fatalf("sem dicionário: %+v", r.dictionary)
	}
	if err := os.Mkdir(filepath.Join(root, "dicionarios"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dicionarios", "pt.tsv"), []byte("segredo\tAssunto reservado.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tap(guideMentionsTab)
	tap(guideGlossaryTab)
	if !slices.Equal(r.dictionary.entries, []guideEntry{{"segredo", "Assunto reservado."}}) || r.canSaveVocabulary() {
		t.Fatalf("glossário: %+v", r.dictionary)
	}
	tap(footerArea)
	if r.settings != settingsHighlight || r.highlightDraft != selection || r.activeAnchor() != position || !reflect.DeepEqual(r.bookSearch, search) || !reflect.DeepEqual(r.pages, paginate(volume, style)) {
		t.Fatal("a consulta alterou seleção, posição, busca ou paginação")
	}
}

func TestContextoEntraDesligadoPorPadrao(t *testing.T) {
	if readerFeatureContext {
		t.Fatal("Contexto/glossário deve entrar desligado até a validação no Oasis")
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Ana viu Ana."
	c := chapter{href: "cap", language: "pt", paragraphs: []string{paragraph}}
	volume := &book{chapters: []chapter{c}, key: "teste", length: len(paragraph)}
	r := reader{data: t.TempDir(), style: style, labels: translations["pt"], reading: true, panel: &testDisplay{}}
	r.useBookPages("livro.epub", volume, paginate(volume, style))
	at := anchor{"cap", 0, 8}
	r.highlightDraft = highlightSelection{word: "Ana", wordAt: at, value: wordRangeAt(c, at)}
	r.settings = settingsHighlight
	ctx := context.Background()
	tap := highlightContext.Min.Add(highlightContext.Size().Div(2))
	if err := r.touchHighlight(ctx, tap); err != nil {
		t.Fatal(err)
	}
	if r.dictionary.guide != guideNone {
		t.Fatal("com a flag desligada o toque no Contexto não pode abrir o guia")
	}
	readerFeatureContext = true
	t.Cleanup(func() { readerFeatureContext = false })
	if err := r.touchHighlight(ctx, tap); err != nil {
		t.Fatal(err)
	}
	if r.dictionary.guide != guideMentions {
		t.Fatal("com a flag ligada o toque no Contexto abre o guia")
	}
}

func TestContextoTrocaDeAbaNoOasis(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c := chapter{href: "a", paragraphs: []string{"Ana viu Ana."}}
	b := &book{key: "amostra", chapters: []chapter{c}, length: 12}
	r := reader{data: filepath.Join(t.TempDir(), "posicoes"), panel: &quickTestDisplay{}, style: style, labels: translations["pt"], reading: true}
	r.useBookPages("amostra.epub", b, paginate(b, style))
	at := anchor{"a", 0, 8}
	r.highlightDraft = highlightSelection{word: "Ana", wordAt: at, value: wordRangeAt(c, at)}
	if err := r.openReadingGuide(ctx, guideMentions); err != nil {
		t.Fatal(err)
	}
	pending := r.dictionaryWork
	if err := r.touchDictionary(ctx, guideGlossaryTab.Min); err != nil {
		t.Fatal(err)
	}
	if pending == nil || pending == r.dictionaryWork {
		t.Fatal("a troca de aba não substituiu o trabalho em segundo plano")
	}
	select {
	case <-pending:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case result := <-r.dictionaryWork:
		if err := r.finishDictionary(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if r.dictionary.guide != guideGlossary || len(r.dictionary.entries) != 0 || !strings.Contains(r.dictionary.notice, "pt.tsv") {
		t.Fatalf("resultado da aba errada: %+v", r.dictionary)
	}
	if err := r.touchDictionary(ctx, guideMentionsTab.Min); err != nil {
		t.Fatal(err)
	}
	pending = r.dictionaryWork
	if err := r.touchDictionary(ctx, footerArea.Min); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-pending:
		if err := r.finishDictionary(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if r.settings != settingsHighlight || r.dictionaryWork != nil || r.highlightDraft.wordAt != at {
		t.Fatalf("a consulta reapareceu após sair")
	}
}
