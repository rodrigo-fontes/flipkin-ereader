package main

import (
	"bytes"
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func readerForPositionTest(t *testing.T) *reader {
	t.Helper()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{data: t.TempDir(), style: style, labels: translations["pt"], panel: &testDisplay{}}
	section := chapter{href: "cap.xhtml", paragraphs: []string{"Um parágrafo.", "Outro parágrafo.", "Mais um parágrafo."}}
	volume := &book{key: "amostra", length: 47, chapters: []chapter{section}}
	pages := []page{{start: anchor{section.href, 0, 0}}, {start: anchor{section.href, 1, 0}}, {start: anchor{section.href, 2, 0}}}
	r.useBookPages(filepath.Join(r.data, "livro.epub"), volume, pages)
	return r
}

func TestPosicaoIlegivelExigeEscolhaEGuardaOriginal(t *testing.T) {
	r := readerForPositionTest(t)
	ctx := context.Background()
	original := []byte("{posição parcial")
	if err := os.WriteFile(r.position, original, 0600); err != nil {
		t.Fatal(err)
	}
	r.loadReadingPosition()
	if err := r.activate(ctx, false); err != nil {
		t.Fatal(err)
	}
	if !r.positionRecovery || r.settings != settingsPositionRecovery || r.reading {
		t.Fatal("posição corrompida deve abrir a caixa de recuperação")
	}
	if err := r.touchPositionRecovery(ctx, retryPosition.Min); err != nil {
		t.Fatal(err)
	}
	if current, err := os.ReadFile(r.position); err != nil || !bytes.Equal(current, original) {
		t.Fatal("tentar novamente precisa preservar a posição anterior")
	}
	if err := r.touchPositionRecovery(ctx, startPosition.Min.Add(image.Pt(1, 1))); err != nil {
		t.Fatal(err)
	}
	backups, err := filepath.Glob(r.position + ".recuperacao-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("cópia para recuperação: %v, %v", backups, err)
	}
	if backup, err := os.ReadFile(backups[0]); err != nil || !bytes.Equal(backup, original) {
		t.Fatal("o conteúdo anterior precisa ficar disponível para recuperação")
	}
	if at, err := loadAnchor(r.position); err != nil || at != r.pages[0].start || !r.reading {
		t.Fatalf("posição depois de aceitar o reinício: %+v, %v", at, err)
	}
}

func TestPodeVirarPaginaEnquantoPosicaoAnteriorEstaGravando(t *testing.T) {
	r := readerForPositionTest(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.shelf = &shelf{data: r.data}
	if err := r.activate(ctx, false); err != nil {
		t.Fatal(err)
	}
	r.deferPageSave = true
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	writing := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	r.startPageSave(r.pageSaveDue, func(file string, at anchor) error {
		close(writing)
		select {
		case <-release:
			return storeAnchor(file, at)
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	select {
	case <-writing:
	case <-ctx.Done():
		t.Fatal("gravação em segundo plano não começou")
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if r.current != 2 || r.saved != 0 || !r.readingPending {
		t.Fatal("a página seguinte precisa ficar visível antes de a gravação terminar")
	}
	close(release)
	if err := r.saveReading(); err != nil {
		t.Fatal(err)
	}
	if at, err := loadAnchor(r.position); err != nil || at != r.pages[2].start || r.readingPending {
		t.Fatalf("ao sair, a posição final precisa ser salva: %+v, %v", at, err)
	}
}
