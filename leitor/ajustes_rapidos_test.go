package main

import (
	"bytes"
	"context"
	"image"
	"testing"
	"time"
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
	top := image.Pt(width/2, 44)
	initial := r.screenCanvas()
	tap(image.Pt(20, 44))
	if r.settings != settingsClosed || !r.quickHandleUntil.IsZero() {
		t.Fatal("toque no canto revelou os ajustes")
	}
	tap(top)
	if r.settings != settingsClosed || r.quickHandleUntil.IsZero() {
		t.Fatal("primeiro toque deveria mostrar apenas a alça")
	}
	revealed := r.screenCanvas()
	if bytes.Equal(initial.Pix, revealed.Pix) {
		t.Fatal("a alça não apareceu no quadro")
	}
	for y := quickTab.Max.Y; y < height; y++ {
		start := revealed.PixOffset(0, y)
		if !bytes.Equal(initial.Pix[start:start+width], revealed.Pix[start:start+width]) {
			t.Fatalf("revelar a alça redesenhou o conteúdo na linha %d", y)
		}
	}
	tap(top)
	if r.settings != settingsQuick || !r.quickHandleUntil.IsZero() {
		t.Fatal("segundo toque deveria expandir o painel sem temporizador")
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	// Outside the panel, the tap is consumed instead of opening the Library.
	tap(image.Pt(width-1, height-1))
	if r.settings != settingsClosed || r.quickHandleUntil.IsZero() || !r.reading || r.current != 1 || r.saved != 1 {
		t.Fatalf("recolher alterou a leitura: estado=%d lendo=%t página=%d salva=%d", r.settings, r.reading, r.current, r.saved)
	}
	deadline := r.quickHandleUntil
	if err := r.expireQuickHandle(ctx, deadline.Add(-time.Millisecond), true); err != nil || r.quickHandleUntil.IsZero() {
		t.Fatalf("a alça sumiu antes do prazo: %v", err)
	}
	if err := r.expireQuickHandle(ctx, deadline, true); err != nil || !r.quickHandleUntil.IsZero() {
		t.Fatalf("a alça não sumiu no prazo: %v", err)
	}
	if !bytes.Equal(initial.Pix, r.screenCanvas().Pix) {
		t.Fatal("após ocultar a alça, o quadro inicial deveria ter sido restaurado")
	}
	tap(top)
	tap(footerArea.Min)
	if !r.reading || !r.quickHandleUntil.IsZero() {
		t.Fatal("toque fora da alça deveria só escondê-la")
	}
	tap(top)
	tap(top)
	tap(top)
	if r.settings != settingsClosed || r.quickHandleUntil.IsZero() {
		t.Fatal("tocar na alça aberta deveria só recolher o painel")
	}
	if consumed, err := r.settingsGesture(ctx, top, image.Pt(width/2, 205)); !consumed || err != nil || r.settings != settingsQuick {
		t.Fatalf("arrasto no topo deveria abrir os controles: %t, %v", consumed, err)
	}
	tap(quickClose.Min)
	if r.settings != settingsClosed || !r.quickHandleUntil.IsZero() || r.current != 1 {
		t.Fatal("Fechar deve devolver a página atual pronta para receber toques")
	}
	tap(image.Pt(width-10, bodyArea.Min.Y+40))
	if r.current != 2 {
		t.Fatal("o primeiro toque depois de Fechar deve virar a página")
	}
	tap(top)
	tap(top)
	_, _, settings, _ := r.quickActions()
	tap(settings.Min)
	tap(r.autoSyncArea().Min)
	if r.settings != settingsAutoSync {
		t.Fatalf("sincronização em estado %d", r.settings)
	}
}

func TestGradeRapidaPreservaAreasDeToque(t *testing.T) {
	for _, reading := range []bool{false, true} {
		r := reader{reading: reading}
		panel, sync, settings, text := r.quickActions()
		tiles := []image.Rectangle{quickLight, quickAuto, quickWiFi, quickAirplane, sync, settings}
		if reading {
			tiles = append(tiles, text)
			if text.Dx() >= panel.Dx()/2 || text.Min.Y != sync.Min.Y || text.Min.Y != settings.Min.Y {
				t.Fatalf("Texto da leitura deveria compartilhar a fileira de ações: %v", text)
			}
		} else if !text.Empty() {
			t.Fatal("a biblioteca não deve reservar espaço para Texto da leitura")
		}
		for i, area := range tiles {
			if !area.In(panel) {
				t.Fatalf("controle fora do painel: %v", area)
			}
			for _, other := range tiles[:i] {
				if area.Overlaps(other) {
					t.Fatalf("controles com áreas de toque sobrepostas: %v e %v", area, other)
				}
			}
		}
	}
}

func TestIndicadorRapidoMostraTrianguloPreenchido(t *testing.T) {
	r := reader{quickHandleUntil: time.Now().Add(quickHandleDuration)}
	down, up := blank(), blank()
	r.paintQuickHandle(down, false)
	r.paintQuickHandle(up, true)
	center := (quickTab.Min.X + quickTab.Max.X) / 2
	if down.GrayAt(center, quickTab.Min.Y+1) != ink || up.GrayAt(center, quickTab.Min.Y+1) != ink {
		t.Fatal("o indicador deveria ter fundo escuro")
	}
	foregroundWidth := func(frame *image.Gray, y int) int {
		span := 0
		for x := center - 20; x < center+20; x++ {
			if frame.GrayAt(x, y) == white {
				span++
			}
		}
		return span
	}
	top, bottom := quickTab.Min.Y+13, quickTab.Min.Y+31
	if foregroundWidth(down, top) != 34 || foregroundWidth(down, bottom) != 2 ||
		foregroundWidth(up, top) != 2 || foregroundWidth(up, bottom) != 34 {
		t.Fatal("triângulos deveriam ser preenchidos e inverter sem sair da posição")
	}
	if down.GrayAt(quickTab.Min.X, quickTab.Min.Y) != white || up.GrayAt(quickTab.Min.X, quickTab.Min.Y) != white {
		t.Fatal("os cantos do indicador deveriam ser arredondados")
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

type quickTestDisplay struct {
	testDisplay
	regions []image.Rectangle
}

func (d *quickTestDisplay) showRegion(_ context.Context, _ *image.Gray, area image.Rectangle) error {
	d.regions = append(d.regions, area)
	return nil
}

func TestPainelRapidoInverteIndicadorJuntoComControles(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	lookup := make(chan struct{})
	r := reader{style: style, labels: translations["pt"], panel: panel, shelf: &shelf{},
		network: &deviceNetwork{state: [2]int{-1, -1}, read: func(ctx context.Context, _ networkRadio) (int, error) {
			select {
			case <-lookup:
				return 1, nil
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}},
	}
	if err := r.revealQuickHandle(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.openQuick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(panel.regions) != 1 || len(panel.renders) != 1 || r.settings != settingsQuick {
		t.Fatal("o painel deveria abrir no mesmo quadro que inverte o indicador")
	}
	if err := r.collapseQuick(ctx); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsClosed || r.quickProbe != nil || len(panel.renders) != 2 {
		t.Fatal("fechar dependia da consulta ao aparelho")
	}
	close(lookup)
}
