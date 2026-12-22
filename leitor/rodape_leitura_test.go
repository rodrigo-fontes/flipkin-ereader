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
	paragraph := strings.Repeat("Um trecho para conferir a posição no capítulo. ", 32)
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
	if r.readingFooterView != footerBookProgress || r.readingFooter() != "" {
		t.Fatal("a leitura deve abrir com páginas e porcentagem do livro")
	}
	r.readingFooterView = footerChapterTime
	if status := r.readingFooter(); status != "Medindo ritmo…" {
		t.Fatal(status)
	}
	now := time.Now().Add(-2 * time.Minute)
	r.trackReadingSession(now)
	r.recordReadingPace(now.Add(2 * time.Second))
	r.recordReadingPace(now.Add(r.deviceOptions.sessionIdleLimit()))
	if r.session.timedPages != 0 {
		t.Fatal("troca imediata ou inatividade não pode calibrar o ritmo")
	}
	r.recordReadingPace(now.Add(time.Minute))
	r.trackReadingSession(now.Add(time.Minute))
	r.recordReadingPace(now.Add(2 * time.Minute))
	if status := r.readingFooter(); !strings.HasPrefix(status, "~") {
		t.Fatal(status)
	}

	point := readingFooterArea.Min.Add(image.Pt(2, 2))
	for _, expected := range []readingFooterView{footerBookTime, footerBookProgress, footerChapterPages, footerChapterTime} {
		exit, err := r.touch(context.Background(), point)
		if expected == footerBookTime && !strings.Contains(r.readingFooter(), "no livro") {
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
	r.current = len(r.pages) - 1
	if status := r.readingFooter(); status != "Fim do capítulo" {
		t.Fatal(status)
	}
	r.finishReadingSession(time.Now())
	r.current = 0
	if r.session.timedPages != 0 || r.session.pageReadingTime != 0 || r.readingFooter() != "Medindo ritmo…" {
		t.Fatal("encerrar a sessão precisa reiniciar a estimativa do rodapé")
	}
	if !readSessionSummary(r.data).Ended.IsZero() {
		t.Fatal("a estimativa do rodapé não deve persistir tempo de um livro sem vínculo")
	}
}
