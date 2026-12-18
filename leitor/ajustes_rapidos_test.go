package main

import (
	"context"
	"image"
	"path/filepath"
	"testing"
	"time"
)

func TestPainelRapidoAbreNoPrimeiroToqueEPreservaContexto(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	top := image.Pt(width/2, 44)
	for _, surface := range []struct {
		name    string
		reading bool
		next    image.Point
	}{
		{"leitura", true, image.Pt(width-10, bodyArea.Min.Y+40)},
		{"biblioteca", false, shelfSearchButton.Min},
	} {
		for _, closeWith := range []struct {
			name  string
			point image.Point
		}{
			{"botao", quickClose.Min},
			{"alca", top},
			{"fora", image.Pt(width-10, height-10)},
		} {
			t.Run(surface.name+"/"+closeWith.name, func(t *testing.T) {
				r := reader{
					reading: surface.reading, current: 1, saved: 1, pages: make([]page, 3),
					book: &book{}, shelf: &shelf{}, style: style,
					position: filepath.Join(t.TempDir(), "posicao.json"),
					labels:   translations["pt"], panel: &testDisplay{},
				}
				tap := func(point image.Point) {
					t.Helper()
					if exit, err := r.touch(ctx, point); exit || err != nil {
						t.Fatalf("toque em %v: saída %t, erro %v", point, exit, err)
					}
				}
				if r.screenCanvas().GrayAt(quickTab.Min.X+quickTab.Dx()/2, quickTab.Min.Y) != ink {
					t.Fatal("a alça precisa estar visível antes do primeiro toque")
				}
				tap(image.Pt(20, 44))
				if r.settings != settingsClosed {
					t.Fatal("toque no canto abriu os controles")
				}
				tap(top)
				if r.settings != settingsQuick {
					t.Fatal("um toque deve abrir o painel")
				}
				tap(closeWith.point)
				if r.settings != settingsClosed || r.reading != surface.reading || r.current != 1 || r.saved != 1 || r.shelfSearch != nil {
					t.Fatalf("fechar mudou o contexto: ajustes=%d leitura=%t página=%d salva=%d", r.settings, r.reading, r.current, r.saved)
				}
				tap(surface.next)
				if surface.reading && r.current != 2 || !surface.reading && r.shelfSearch == nil {
					t.Fatal("o primeiro toque após fechar não executou o comando")
				}
			})
		}
	}
}

func TestControlesRapidosNaoInterceptamBuscaOuBloqueioDeToque(t *testing.T) {
	r := reader{reading: true, touchLocked: true}
	ctx := context.Background()
	top := image.Pt(width/2, 44)
	if exit, err := r.touch(ctx, top); err != nil || exit || r.settings != settingsClosed {
		t.Fatalf("toque bloqueado abriu os controles: saída=%t erro=%v", exit, err)
	}
	if consumed, err := r.settingsGesture(ctx, &top, top.Add(image.Pt(0, 180)), true); err != nil || consumed {
		t.Fatalf("arraste bloqueado foi tratado: %t, %v", consumed, err)
	}
	query := ""
	r.reading, r.touchLocked, r.shelfSearch = false, false, &query
	if consumed, err := r.settingsGesture(ctx, &top, top.Add(image.Pt(0, 180)), true); err != nil || consumed {
		t.Fatalf("arraste no teclado de busca foi tratado pelo painel: %t, %v", consumed, err)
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
	r := reader{}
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
	if err := r.openQuick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(panel.regions) != 0 || len(panel.renders) != 1 || r.settings != settingsQuick {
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
