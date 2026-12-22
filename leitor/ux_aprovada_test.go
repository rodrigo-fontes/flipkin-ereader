package main

import (
	"context"
	"encoding/json"
	"image"
	"strings"
	"testing"
	"time"
)

func TestNotaConfirmaSomenteNoBotaoVisivel(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	r := reader{style: style, labels: translations["pt"], language: "pt", panel: &testDisplay{},
		settings: settingsReadingNote, saved: -1, book: &book{key: "nota"}}
	r.noteForm = readingNoteForm{discard: true, note: readingNote{Text: strings.Repeat("uma alteração ", 20)}}
	_, discard, keep := r.noteConfirmationLayout()
	if err := r.touchReadingNote(ctx, footerArea.Min); err != nil || !r.noteForm.discard {
		t.Fatalf("toque no rodapé vazio alterou a confirmação: %v", err)
	}
	if err := r.touchReadingNote(ctx, keep.Min); err != nil || r.noteForm.discard || r.noteForm.note.Text == "" {
		t.Fatalf("continuar editando perdeu o rascunho: %v", err)
	}
	r.noteForm.discard = true
	if err := r.touchReadingNote(ctx, discard.Min); err != nil || r.settings == settingsReadingNote || r.noteForm.note.Text != "" {
		t.Fatalf("descartar deve fechar e limpar o rascunho: %v", err)
	}
}

func TestVoltarDaContaMantemSincronizacaoEmCurso(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, reading := range []bool{false, true} {
		r := readerForPrivacyTest(t)
		r.style, r.panel, r.labels, r.language = style, &testDisplay{}, translations["pt"], "pt"
		r.settings, r.reading, r.saved = settingsAutoSync, reading, -1
		r.shelf = &shelf{}
		if reading {
			r.loadBook("livro.epub", &book{key: "livro", chapters: []chapter{{href: "cap.xhtml", paragraphs: []string{"Uma frase."}}}, length: 11})
		}
		ctx, cancel := context.WithCancel(context.Background())
		sync := make(chan manualSyncResult)
		r.manualSync, r.manualSyncCancel = sync, cancel
		err := r.touchAccount(context.Background(), accountSyncButton.Min)
		if err != nil || r.settings != settingsClosed || r.manualSync != sync || ctx.Err() != nil {
			cancel()
			t.Fatalf("voltar (leitura=%t) alterou o envio: %v", reading, err)
		}
		r.settings = settingsAutoSync
		err = r.touchAccount(context.Background(), accountCancelSync.Min)
		cancelled := ctx.Err() != nil
		cancel()
		if err != nil || !cancelled || !r.manualSyncCancelled || r.settings != settingsAutoSync {
			t.Fatalf("o botão cancelar não solicitou o cancelamento: %v", err)
		}
	}
}

func TestToqueNoBotaoFraseNaoEConsumidoPelaAlca(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	section := chapter{href: "cap.xhtml", paragraphs: []string{"Uma frase curta. A segunda frase."}}
	r := reader{style: style, labels: translations["pt"], data: t.TempDir(), reading: true}
	r.loadBook("livro.epub", &book{key: "livro", chapters: []chapter{section}, length: len(section.paragraphs[0]) + 1})
	first := anchor{Chapter: section.href}
	r.pages = []page{{lines: []line{{
		text: section.paragraphs[0], at: first, sourceEnd: len(section.paragraphs[0]),
		y: bodyArea.Min.Y + r.layoutFace().Metrics().Ascent.Ceil(),
	}}}}
	r.settings = settingsHighlight
	r.highlightDraft.value = readingHighlight{Start: first, End: anchor{Chapter: section.href, Byte: 3}}
	start, _ := r.highlightHandles()
	point := image.Pt(start.X, highlightExtend.Max.Y-1)
	if start == (image.Point{}) || !point.In(highlightExtend) || start.Y-point.Y > 46 {
		t.Fatalf("o teste precisa de uma alça adjacente ao botão: %v, %v", start, point)
	}
	var gesture highlightGesture
	gesture.begin(&r, point, time.Now())
	if gesture.captured {
		t.Fatal("a alça capturou o toque do botão + Frase")
	}
}

func TestSincronizacaoMostraEscolhaPendenteNoApp(t *testing.T) {
	r := reader{
		language: "pt", labels: translations["pt"], settings: settingsClosed, manualSyncBack: settingsAutoSync,
		shelf: &shelf{metadata: map[string]json.RawMessage{"livro": json.RawMessage(`{"confirmacao_pendente":true}`)}},
	}
	if err := r.finishManualSync(context.Background(), manualSyncResult{}, false); err != nil {
		t.Fatal(err)
	}
	if got := r.manualSyncOutcome; got != "Escolha a posição no app" {
		t.Fatalf("a sincronização ainda precisa de uma escolha no app: %q", got)
	}
}
