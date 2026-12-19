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
		book: &book{}, style: style, labels: translations["pt"], panel: &testDisplay{}, data: t.TempDir(),
	}
	ctx := context.Background()
	tap := func(point image.Point) {
		t.Helper()
		if exit, err := r.touch(ctx, point); exit || err != nil {
			t.Fatalf("toque em %v: saída %t, erro %v", point, exit, err)
		}
	}
	top := image.Pt(20, 44)
	initial := r.screenCanvas()
	if initial.GrayAt(quickTab.Min.X, quickTab.Min.Y+quickTab.Dy()/2) != ink {
		t.Fatal("a alça precisa estar visível antes de qualquer toque")
	}
	tap(top)
	if r.settings != settingsQuick {
		t.Fatal("o primeiro toque em qualquer ponto da faixa deve abrir os controles")
	}
	tap(top)
	if r.settings != settingsQuick {
		t.Fatal("a faixa superior não deve fechar o painel aberto")
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	tap(image.Pt(width-1, height-1))
	if r.settings != settingsClosed || !r.reading || r.current != 1 || r.saved != 1 {
		t.Fatalf("fechar por toque externo alterou a leitura: estado=%d lendo=%t página=%d salva=%d", r.settings, r.reading, r.current, r.saved)
	}
	if !bytes.Equal(initial.Pix, r.screenCanvas().Pix) {
		t.Fatal("a alça e a página precisam permanecer visíveis após fechar")
	}
	tap(image.Pt(width/2, bodyArea.Min.Y+100))
	if r.current != 2 {
		t.Fatal("o primeiro toque no centro após fechar deve avançar")
	}
	tap(image.Pt(width/3-1, bodyArea.Min.Y+100))
	if r.current != 1 {
		t.Fatal("um toque no terço esquerdo deve voltar")
	}
	if consumed, err := r.settingsGesture(ctx, top, image.Pt(20, 205)); !consumed || err != nil || r.settings != settingsQuick {
		t.Fatalf("arrasto no topo deveria abrir os controles: %t, %v", consumed, err)
	}
	panel, _, _, _ := r.quickActions()
	tap(quickGripArea(panel).Min)
	if r.settings != settingsClosed {
		t.Fatal("o puxador da borda inferior deve fechar o painel")
	}
	tap(top)
	tap(quickClose.Min)
	if r.settings != settingsClosed || r.current != 1 {
		t.Fatal("Fechar deve devolver a página atual pronta para receber toques")
	}
	tap(image.Pt(width-10, bodyArea.Min.Y+100))
	if r.current != 2 {
		t.Fatal("o primeiro toque à direita depois de Fechar deve avançar")
	}
	tap(top)
	_, _, settings, _ := r.quickActions()
	tap(settings.Min)
	tap(r.autoSyncArea().Min)
	if r.settings != settingsAutoSync {
		t.Fatalf("sincronização em estado %d", r.settings)
	}
}

func TestPainelRapidoOmiteLinhaCortada(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{reading: true, settings: settingsQuick, book: &book{}, style: style, labels: translations["pt"]}
	panel, _, _, _ := r.quickActions()
	r.pages = []page{{lines: []line{
		{text: "linha cortada", y: panel.Max.Y + 44},
		{text: "linha inteira", y: panel.Max.Y + 140},
	}}}
	canvas := r.quickCanvas(image.Rectangle{})
	inkIn := func(top, bottom int) bool {
		for y := top; y < bottom; y++ {
			for x := 94; x < 420; x++ {
				if canvas.GrayAt(x, y).Y < muted.Y {
					return true
				}
			}
		}
		return false
	}
	if inkIn(panel.Max.Y, panel.Max.Y+62) || !inkIn(panel.Max.Y+92, panel.Max.Y+155) {
		t.Fatal("o painel deve omitir toda a linha cortada e conservar a primeira linha inteira")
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

func TestIndicadorRapidoDesenhaChevronEmCadaDirecao(t *testing.T) {
	r := reader{}
	down, up := blank(), blank()
	r.paintQuickHandle(down)
	paintQuickChevron(up, quickTab, ink, true)
	center := (quickTab.Min.X + quickTab.Max.X) / 2
	corner := center - 12
	top := quickTab.Min.Y + 12
	bottom := top + 12
	if down.GrayAt(corner, top) != ink || down.GrayAt(center, bottom) != ink ||
		up.GrayAt(center, top) != ink || up.GrayAt(corner, bottom) != ink {
		t.Fatal("os chevrons precisam apontar para baixo e para cima")
	}
	r.touchLocked = true
	locked := blank()
	r.paintQuickHandle(locked)
	if locked.GrayAt(corner, top) != white {
		t.Fatal("a alça não deve aparecer com o toque bloqueado")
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

func TestPainelRapidoPodeCancelarAntesDeAbrir(t *testing.T) {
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
	if len(panel.regions) != 0 || len(panel.renders) != 0 || r.settings != settingsQuickPending {
		t.Fatal("a sondagem não deve abrir o painel antes da resposta")
	}
	pending := r.quickProbe
	if err := r.touchSettings(ctx, quickHandle.Min); err != nil {
		t.Fatal(err)
	}
	close(lookup)
	select {
	case result := <-pending:
		if err := r.finishQuickProbe(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("sondagem cancelada não encerrou")
	}
	if r.settings != settingsClosed || r.quickProbe != nil || len(panel.renders) != 0 {
		t.Fatal("uma sondagem cancelada não deve reabrir os controles")
	}
}

func TestPainelRapidoPrimeiroQuadroUsaEstadoAtual(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &quickTestDisplay{}
	release := make(chan struct{})
	r := reader{style: style, labels: translations["pt"], panel: panel, shelf: &shelf{},
		network: &deviceNetwork{state: [2]int{-1, -1}, read: func(ctx context.Context, _ networkRadio) (int, error) {
			select {
			case <-release:
				return 1, nil
			case <-ctx.Done():
				return 0, ctx.Err()
			}
		}},
	}
	if err := r.openQuick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(panel.renders) != 0 {
		t.Fatal("os controles apareceram antes de ler o estado atual")
	}
	close(release)
	select {
	case result := <-r.quickProbe:
		if err := r.finishQuickProbe(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("sondagem não respondeu")
	}
	if len(panel.renders) != 1 || r.settings != settingsQuick || r.network.state != [2]int{1, 1} {
		t.Fatalf("primeiro quadro sem o estado da sondagem: telas=%d, estado=%v", len(panel.renders), r.network.state)
	}
}

func TestPainelRapidoNaoAbreQuandoTelaEstaIndisponivel(t *testing.T) {
	r := reader{settings: settingsQuickPending}
	if err := r.finishQuickProbe(context.Background(), quickDeviceSnapshot{target: settingsQuick}, false); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsClosed {
		t.Fatal("a sondagem não deve abrir os controles com a tela indisponível")
	}
}
