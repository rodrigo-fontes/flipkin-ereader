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
	if status := r.readingFooter(); status.value != "Medindo ritmo…" {
		t.Fatal(status)
	}
	now := time.Now()
	r.trackReadingSession(now)
	r.recordReadingPace(now.Add(2 * time.Second))
	r.recordReadingPace(now.Add(r.deviceOptions.sessionIdleLimit()))
	if r.session.timedPages != 0 {
		t.Fatal("troca imediata ou inatividade não pode calibrar o ritmo")
	}
	r.recordReadingPace(now.Add(time.Minute))
	r.trackReadingSession(now.Add(time.Minute))
	r.recordReadingPace(now.Add(2 * time.Minute))
	if status := r.readingFooter(); !strings.HasPrefix(status.value, "~ ") {
		t.Fatal(status)
	}

	point := readingFooterArea.Min.Add(image.Pt(2, 2))
	for _, expected := range []readingFooterView{footerBookProgress, footerChapterPages, footerChapterTime} {
		exit, err := r.touch(context.Background(), point)
		if err != nil || exit || r.readingFooterView != expected || r.current != 0 || !r.reading || r.settings != settingsClosed {
			t.Fatalf("toque no rodapé: vista=%d, página=%d, saída=%t, erro=%v", r.readingFooterView, r.current, exit, err)
		}
	}
	r.current = len(r.pages) - 1
	if status := r.readingFooter(); status.value != "Fim do capítulo" {
		t.Fatal(status)
	}
}
