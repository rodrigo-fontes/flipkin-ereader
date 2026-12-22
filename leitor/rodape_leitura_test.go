package main

import (
	"context"
	"image"
	"strings"
	"testing"
	"time"
)

func TestReadingFooterCyclesWithoutMovingTheBook(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	paragraph := strings.Repeat("Um trecho para conferir a posição na leitura. ", 32)
	volume := &book{
		key: "livro", length: 20 * (len(paragraph) + 1),
		chapters: []chapter{{href: "capitulo.xhtml"}},
	}
	for range 20 {
		volume.chapters[0].paragraphs = append(volume.chapters[0].paragraphs, paragraph)
	}

	panel := &quickTestDisplay{}
	r := reader{style: style, labels: translations["pt"], data: t.TempDir(), panel: panel, reading: true}
	r.loadBook("livro.epub", volume)
	if len(r.pages) < 3 {
		t.Fatalf("a prova exige pelo menos três páginas, tem %d", len(r.pages))
	}
	if r.readingFooterView != footerBookPages || !strings.HasPrefix(r.readingFooter(), "Páginas · 1 /") {
		t.Fatal("a leitura deve abrir com a contagem de páginas do livro")
	}
	r.readingFooterView = footerReadingPace
	if status := r.readingFooter(); status != "Medindo ritmo · 0/2" {
		t.Fatal(status)
	}
	now := time.Now().Add(-2 * time.Minute)
	r.trackReadingSession(now)
	r.recordReadingPace(now.Add(2 * time.Second))
	r.recordReadingPace(now.Add(r.deviceOptions.sessionIdleLimit()))
	if r.readingPace.pages != 0 {
		t.Fatal("troca imediata ou inatividade não pode calibrar o ritmo")
	}
	r.recordReadingPace(now.Add(time.Minute))
	if status := r.readingFooter(); status != "Medindo ritmo · 1/2" {
		t.Fatal(status)
	}
	r.trackReadingSession(now.Add(time.Minute))
	r.recordReadingPace(now.Add(2 * time.Minute))
	if status := r.readingFooter(); status != "Ritmo · 60 pág/h" {
		t.Fatal(status)
	}

	point := readingFooterArea.Min.Add(image.Pt(2, 2))
	for _, expected := range []readingFooterView{footerBookPages, footerBookProgress, footerReadingPace} {
		exit, err := r.touch(context.Background(), point)
		if expected == footerBookProgress && !strings.HasPrefix(r.readingFooter(), "Progresso ·") {
			t.Fatal(r.readingFooter())
		}
		if err != nil || exit || r.readingFooterView != expected || r.current != 0 || !r.reading || r.settings != settingsClosed {
			t.Fatalf("toque no rodapé: vista=%d, página=%d, saída=%t, erro=%v", r.readingFooterView, r.current, exit, err)
		}
	}
	// A faixa liberada pelo rodapé volta a aceitar a virada de página.
	exit, err := r.touch(context.Background(), image.Pt(right-10, footerTop+12))
	if err != nil || exit || r.current != 1 || !r.reading {
		t.Fatalf("a faixa liberada deve virar a página: página=%d, saída=%t, erro=%v", r.current, exit, err)
	}
	r.finishReadingSession(time.Now())
	if r.readingPace.pages < 2 || !strings.HasPrefix(r.readingFooter(), "Ritmo · ") {
		t.Fatal("pausar a leitura não deve descartar o ritmo deste livro em memória")
	}
	r.book = &book{key: "outro livro"}
	if status := r.readingFooter(); status != "Medindo ritmo · 0/2" {
		t.Fatal("o ritmo não pode passar para outro livro", status)
	}
	if !readSessionSummary(r.data).Ended.IsZero() {
		t.Fatal("a estimativa do rodapé não deve persistir tempo de um livro sem vínculo")
	}
}
