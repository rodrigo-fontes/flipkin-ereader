package main

import (
	"context"
	"image"
	"testing"
)

func TestPainelRapidoPreservaPaginaEOFechaSemNavegar(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		reading: true, current: 1, saved: 1, pages: make([]page, 3),
		book: &book{}, style: style, labels: translations["pt"], panel: &testDisplay{},
	}
	ctx := context.Background()
	tap := func(point image.Point) {
		t.Helper()
		if exit, err := r.touch(ctx, point); exit || err != nil {
			t.Fatalf("toque em %v: saída %t, erro %v", point, exit, err)
		}
	}
	if consumed, err := r.settingsGesture(ctx, image.Pt(width/2, 44), image.Pt(width/2, 205)); !consumed || err != nil {
		t.Fatalf("arrasto não abriu os ajustes: %t, %v", consumed, err)
	}
	if r.settings != settingsQuick || !r.hasOpenedQuick {
		t.Fatalf("estado após abrir: %d", r.settings)
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	tap(footerArea.Min)
	if r.settings != settingsClosed || !r.reading || r.current != 1 || r.saved != 1 {
		t.Fatalf("fechar o painel alterou a leitura: estado=%d lendo=%t página=%d salva=%d", r.settings, r.reading, r.current, r.saved)
	}
	tap(quickHandle.Min)
	tap(quickSettings.Min)
	tap(r.autoSyncArea().Min)
	if r.settings != settingsAutoSync {
		t.Fatalf("sincronização em estado %d", r.settings)
	}
}

func TestPreferenciaDeSincronizacaoSobreviveReabertura(t *testing.T) {
	r := reader{data: t.TempDir()}
	if readAutoSync(r.data) {
		t.Fatal("envio automático deve começar desligado em instalação nova")
	}
	for _, enabled := range []bool{true, false} {
		if err := r.setAutoSync(enabled); err != nil {
			t.Fatal(err)
		}
		if r.autoSync != enabled || readAutoSync(r.data) != enabled {
			t.Fatalf("não persistiu preferência %t", enabled)
		}
	}
}

func TestFaixaDeLuzSelecionaOsLimites(t *testing.T) {
	_, _, track := lightControls(quickLight)
	for _, tc := range []struct{ x, want int }{
		{track.Min.X - 99, 0},
		{track.Min.X + track.Dx()/2, 12},
		{track.Max.X + 99, 24},
	} {
		if got := sliderValue(track, tc.x); got != tc.want {
			t.Fatalf("nível em %d = %d, esperado %d", tc.x, got, tc.want)
		}
	}
}
