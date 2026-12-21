package main

import (
	"context"
	"errors"
	"image"
	"os"
	"testing"
)

func TestBookFinishNeedsExplicitConfirmation(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		style: style, labels: translations["pt"], language: "pt", data: t.TempDir(),
		panel: &testDisplay{}, reading: true, book: &book{key: "livro", title: "O livro"},
		pages: []page{{progress: 8900}, {progress: 9300}},
	}
	ctx := context.Background()
	if !r.quickFinishArea().Empty() {
		t.Fatal("o atalho deve aparecer depois de 90%")
	}
	r.current++
	if r.quickFinishArea().Empty() {
		t.Fatal("faltou o atalho de conclusão")
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsBookFinish || r.finishBook.confirmed {
		t.Fatal("avançar além da última página só deve abrir a confirmação")
	}
	if _, err := os.Stat(r.completionPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("avançar gravou uma conclusão: %v", err)
	}
	if _, err := r.touch(ctx, finishReturn.Min.Add(image.Pt(3, 3))); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsClosed || r.current != 1 {
		t.Fatal("voltar deve manter a última página")
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := r.touch(ctx, finishConfirm.Min.Add(image.Pt(3, 3))); err != nil {
		t.Fatal(err)
	}
	if !r.finishBook.confirmed {
		t.Fatal("a confirmação deve salvar a conclusão local")
	}
	if err := r.openBookFinish(ctx); err != nil || !r.finishBook.confirmed {
		t.Fatalf("a conclusão deve continuar disponível depois de reabrir: %v", err)
	}
}
