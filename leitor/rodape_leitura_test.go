package main

import (
	"bytes"
	"context"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRodapeDaLeituraAnunciaOTipoDeRetorno(t *testing.T) {
	fixture := filepath.Join(t.TempDir(), "prova.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", fixture).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	epub, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []struct {
		lang, home, library string
	}{
		{"pt", "Início", "Biblioteca"},
		{"en", "Home", "Library"},
		{"es", "Inicio", "Biblioteca"},
	} {
		for _, mode := range []struct {
			name                             string
			automatic, details, stale, first bool
		}{
			{name: "manual", details: true},
			{name: "primeira_pagina", details: true, first: true},
			{name: "automatico", automatic: true, details: true},
			{name: "grade", details: false},
			{name: "arquivo removido", details: true, stale: true},
		} {
			t.Run(locale.lang+"/"+mode.name, func(t *testing.T) {
				dir := t.TempDir()
				filename := filepath.Join(dir, "prova.epub")
				if err := os.WriteFile(filename, epub, 0600); err != nil {
					t.Fatal(err)
				}
				style, err := newTypography()
				if err != nil {
					t.Fatal(err)
				}
				s := &shelf{dir: dir, data: dir}
				if err := s.refresh(); err != nil {
					t.Fatal(err)
				}
				var firstFrame *image.Gray
				panel := &testDisplay{inspect: func(frame *image.Gray) { firstFrame = frame }}
				r := reader{style: style, labels: translations[locale.lang], language: locale.lang,
					data: dir, shelf: s, panel: panel, automatic: mode.automatic, saved: -1}
				ctx := context.Background()
				if err := r.openShelfBook(ctx, 0); err != nil {
					t.Fatal(err)
				}
				initialFrame := firstFrame
				wantPage := 0
				if !mode.first {
					if err := r.turn(ctx, 1); err != nil {
						t.Fatal(err)
					}
					wantPage = 1
				}
				if !r.reading || r.current != wantPage || r.saved != wantPage {
					t.Fatalf("posição inicial = %d, salva = %d, lendo = %t", r.current, r.saved, r.reading)
				}
				// Reaplique o idioma no aparelho enquanto o livro está aberto.
				r.settings = settingsLanguage
				for i, language := range wingLanguages {
					if language.code == locale.lang {
						if exit, err := r.touch(ctx, settingsRow(i).Min); exit || err != nil {
							t.Fatalf("trocar idioma: saída=%t, erro=%v", exit, err)
						}
						break
					}
				}
				for _, want := range []settingsState{settingsReady, settingsClosed} {
					if exit, err := r.touch(ctx, footerArea.Min); exit || err != nil || r.settings != want {
						t.Fatalf("voltar dos idiomas: saída=%t, estado=%d, erro=%v", exit, r.settings, err)
					}
				}
				wantLabel := locale.home
				if !mode.details {
					// Sem um livro correspondente na estante, retorne à grade.
					s.selected = -1
					wantLabel = locale.library
				}
				if got := r.readingReturnLabel(); got != wantLabel {
					t.Fatalf("rodapé = %q, esperado %q", got, wantLabel)
				}
				compareRegion := func(got, want *image.Gray) {
					t.Helper()
					area := want.Bounds()
					for y := area.Min.Y; y < area.Max.Y; y++ {
						gi := got.PixOffset(area.Min.X, y)
						wi := want.PixOffset(area.Min.X, y)
						if !bytes.Equal(got.Pix[gi:gi+area.Dx()], want.Pix[wi:wi+area.Dx()]) {
							t.Fatalf("rodapé diferente em y = %d", y)
						}
					}
				}
				compareRegion(initialFrame, footerButtonFrame(style, locale.home, false))
				for _, pressed := range []bool{false, true} {
					want := footerButtonFrame(style, wantLabel, pressed)
					compareRegion(r.readingCanvas(pressed), want)
					compareRegion(r.readingReturnFrame(pressed), want)
				}
				if mode.stale {
					if err := os.Remove(filename); err != nil {
						t.Fatal(err)
					}
				}
				if exit, err := r.touch(ctx, footerArea.Min); exit || err != nil || r.reading {
					t.Fatalf("toque no rodapé: saída=%t, lendo=%t, erro=%v", exit, r.reading, err)
				}
				if got := s.continueView; got != (mode.details && !mode.stale) {
					t.Fatalf("abriu detalhe = %t, esperado %t", got, mode.details && !mode.stale)
				}
				if s.continueView {
					if exit, err := r.touch(ctx, shelfRead.Min); exit || err != nil {
						t.Fatalf("continuar leitura: saída=%t, erro=%v", exit, err)
					}
					if !r.reading || r.current != wantPage || r.saved != wantPage {
						t.Fatalf("retomada mudou a posição: atual=%d, salva=%d, lendo=%t", r.current, r.saved, r.reading)
					}
				}
			})
		}
	}
}
