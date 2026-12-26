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

func TestBotaoFisicoVoltaDoFimDoLivroParaAUltimaPagina(t *testing.T) {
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
	r.current = 1
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsBookFinish {
		t.Fatal("a prova exige a tela de fim de livro aberta")
	}
	if err := r.turn(ctx, -1); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsClosed || r.current != 1 || !r.reading {
		t.Fatalf("voltar devia fechar na última página: ajustes=%v página=%d lendo=%t", r.settings, r.current, r.reading)
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsBookFinish {
		t.Fatal("reabrir o fim do livro falhou")
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsBookFinish {
		t.Fatal("avançar na tela de fim não deve sair dela nem confirmar")
	}
	if r.finishBook.confirmed {
		t.Fatal("avançar na tela de fim não pode confirmar a conclusão")
	}
}

func TestFimDoLivroComToqueBloqueadoMostraInstrucao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		style: style, labels: translations["pt"], language: "pt", data: t.TempDir(),
		panel: &testDisplay{}, reading: true, book: &book{key: "livro", title: "O livro"},
		pages: []page{{progress: 9300}},
	}
	faixa := image.Rect(0, 1636, width, height)
	bloqueado := func(locked bool) *image.Gray {
		r.touchLocked = locked
		return r.bookFinishCanvas(image.Rectangle{})
	}
	com := bloqueado(true)
	sem := bloqueado(false)
	if tintas(com, faixa) == 0 {
		t.Fatal("a instrução de desbloqueio não aparece na tela de fim com toque bloqueado")
	}
	if tintas(sem, faixa) != 0 {
		t.Fatal("sem bloqueio a faixa inferior devia ficar vazia")
	}
	mensagem := "Toque bloqueado: bloqueie e acorde o aparelho para liberar."
	referencia := blank()
	x0 := (width - measure(style.detail, mensagem)) / 2
	write(referencia, style.detail, x0, 1658, mensagem, muted)
	for y := faixa.Min.Y; y < faixa.Max.Y; y++ {
		for x := faixa.Min.X; x < faixa.Max.X; x++ {
			if com.GrayAt(x, y) != referencia.GrayAt(x, y) {
				t.Fatalf("a faixa inferior não é a instrução de desbloqueio em (%d,%d)", x, y)
			}
		}
	}
}

func TestInstrucaoDeToqueBloqueadoCabeNasMargens(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for lang, labels := range translations {
		r := reader{style: style, labels: labels, language: lang}
		if width := measure(style.detail, r.finishTouchLockedInstruction()); width > right-margin {
			t.Errorf("%s: instrução de desbloqueio com %d px para %d px úteis", lang, width, right-margin)
		}
	}
}
