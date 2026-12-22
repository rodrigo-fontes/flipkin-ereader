package main

import (
	"context"
	"image"
	"path/filepath"
	"testing"
)

func TestReinicioPelasConfiguracoesConfirmaESalvaPosicao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	want := anchor{Chapter: "capitulo.xhtml", Paragraph: 2, Byte: 15}
	r := reader{
		shelf: &shelf{data: dir}, data: dir, book: &book{key: "livro"},
		bookPath: filepath.Join(dir, "livro.epub"), position: filepath.Join(dir, "livro.json"),
		pages: []page{{start: want}}, saved: -1, readingPending: true, automatic: true,
		style: style, labels: translations["pt"], panel: &testDisplay{},
	}
	calls := 0
	r.restartDevice = func(context.Context) error {
		calls++
		if got, err := loadAnchor(r.position); err != nil || got != want {
			t.Fatalf("posição antes de reiniciar = %+v, erro %v", got, err)
		}
		if r.shelf.last.Key != r.book.key || r.readingPending {
			t.Fatal("reinício solicitado antes de guardar o último livro")
		}
		return nil
	}
	tap := func(point image.Point) {
		t.Helper()
		if exit, err := r.touch(context.Background(), point); exit || err != nil {
			t.Fatalf("toque em %v: saída %t, erro %v", point, exit, err)
		}
	}
	tap(shelfSettings.Min)
	tap(r.aboutArea().Min)
	tap(r.restartArea().Min)
	tap(r.restartArea().Min)
	if r.settings != settingsConfirm || calls != 0 {
		t.Fatalf("estado %v e %d reinícios antes da confirmação", r.settings, calls)
	}
	tap(settingsCancelButton.Min)
	if r.settings != settingsAbout || calls != 0 {
		t.Fatalf("cancelar deixou estado %v e %d reinícios", r.settings, calls)
	}
	tap(r.restartArea().Min)
	tap(settingsConfirmButton.Min)
	tap(settingsConfirmButton.Min)
	if r.settings != settingsRestarting || calls != 1 {
		t.Fatalf("estado %v e %d reinícios após confirmar", r.settings, calls)
	}
}

func TestFalhaAoSalvarPosicaoImpedeReinicio(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		settings: settingsConfirm, position: t.TempDir(), saved: -1, readingPending: true,
		pages: []page{{start: anchor{Chapter: "capitulo.xhtml"}}},
		style: style, labels: translations["pt"], panel: &testDisplay{},
		restartDevice: func(context.Context) error {
			t.Fatal("reinício solicitado embora a posição não tenha sido salva")
			return nil
		},
	}
	if err := r.restartFromSettings(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsConfirm || r.settingsNotice != r.labels.saveFailed || !r.readingPending {
		t.Fatalf("estado %v, aviso %q, posição pendente %t", r.settings, r.settingsNotice, r.readingPending)
	}
}

func TestToqueRepetidoNoReinicioComSyncNaoConfirma(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{settings: settingsAbout, testSync: &testSync{}, style: style, labels: translations["pt"], panel: &testDisplay{}}
	restart := r.restartArea()
	for _, x := range []int{restart.Min.X + 10, restart.Max.X - 10} {
		r.settings = settingsAbout
		point := image.Pt(x, (restart.Min.Y+restart.Max.Y)/2)
		for range 2 {
			if err := r.touchSettings(context.Background(), point); err != nil {
				t.Fatal(err)
			}
		}
		if r.settings != settingsConfirm {
			t.Fatalf("um segundo toque em %v fechou ou avançou a confirmação", point)
		}
	}
}

func TestSobreExibeSaudeSomenteComValorDisponivel(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"], settings: settingsAbout,
		batteryHealth: func() int { return -1 }, deviceBatteryHealth: -1,
	}
	without := r.settingsCanvas(image.Rectangle{})
	if r.restartArea() != settingsRow(3) {
		t.Fatal("a tela reservou espaço para a saúde indisponível")
	}
	r.deviceBatteryHealth = 0
	if r.hasBatteryHealth() || r.restartArea() != settingsRow(3) {
		t.Fatal("a tela deveria ocultar uma estimativa arredondada para 0%")
	}
	badgeX := margin + 8
	// Exportar log segue Reiniciar e também desce quando há saúde da bateria.
	badgeY := settingsRow(5).Min.Y + (settingsRow(5).Dy()-90)/2
	if without.GrayAt(badgeX, badgeY) != white {
		t.Fatal("uma sexta linha apareceu sem a saúde da bateria")
	}
	r.deviceBatteryHealth = 83
	with := r.settingsCanvas(image.Rectangle{})
	if r.restartArea() != settingsRow(4) || with.GrayAt(badgeX, badgeY) != ink {
		t.Fatal("a linha de saúde deveria aparecer quando há um valor")
	}
}

func TestSobreDistinguePacoteLocalDeIntegracaoIndisponivel(t *testing.T) {
	original := oasisDeviceAPI
	t.Cleanup(func() { oasisDeviceAPI = original })
	r := reader{oasisIntegration: true, labels: translations["pt"]}
	oasisDeviceAPI = ""
	if got := r.oasisIntegrationNotice(); got != "Pacote local. Sem sincronização com o FlipKin." {
		t.Fatalf("aviso do pacote local: %q", got)
	}
	oasisDeviceAPI = "https://example.invalid"
	if got := r.oasisIntegrationNotice(); got != "Integração indisponível. A leitura continua local." {
		t.Fatalf("aviso de falha ao preparar integração: %q", got)
	}
	r.integrationSync = &integrationSync{}
	if got := r.oasisIntegrationNotice(); got != "" {
		t.Fatalf("aviso inesperado para a integração ativa: %q", got)
	}
}

func TestAjustesRefrescoCompletoSoNaTrocaDeLayout(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &testDisplay{}
	r := reader{panel: panel, style: style, labels: translations["pt"], book: &book{}, pages: []page{{}}, saved: -1}
	for _, state := range []settingsState{settingsReady, settingsLighting, settingsLighting, settingsReady, settingsClosed} {
		r.settings = state
		if err := r.show(context.Background(), false); err != nil {
			t.Fatal(err)
		}
	}
	want := []bool{true, true, false, true, true}
	for i, full := range want {
		if panel.renders[i] != full {
			t.Fatalf("refrescos=%v, esperado %v", panel.renders, want)
		}
	}
}
