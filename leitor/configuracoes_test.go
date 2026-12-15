package main

import (
	"context"
	"image"
	"path/filepath"
	"testing"
)

func TestCadastroDeRedeEPareamentoAbremAjustesDoKindle(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, settings := range []settingsState{settingsWiFiNetworks, settingsBluetooth} {
		requests := 0
		r := reader{
			settings: settings, style: style, labels: translations["pt"], panel: &testDisplay{},
			bluetooth: &deviceBluetooth{value: 1},
			nativeSettings: func(context.Context) error {
				requests++
				return nil
			},
		}
		point := settingsBluetoothPair.Min
		if settings == settingsWiFiNetworks {
			_, native := r.wifiActions()
			point = native.Min
			for _, label := range nativeSettingsTranslations {
				if measure(style.ui, label[0]) > native.Dx()-32 {
					t.Fatalf("texto %q não cabe no botão", label[0])
				}
			}
		}
		exit, err := r.touch(context.Background(), point)
		if err != nil || !exit || requests != 1 {
			t.Fatalf("estado %v: saída %v, solicitações %d, erro %v", settings, exit, requests, err)
		}
	}
}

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
	badgeY := settingsRow(4).Min.Y + (settingsRow(4).Dy()-90)/2
	if without.GrayAt(badgeX, badgeY) != white {
		t.Fatal("uma quinta linha apareceu sem a saúde da bateria")
	}
	r.deviceBatteryHealth = 83
	with := r.settingsCanvas(image.Rectangle{})
	if r.restartArea() != settingsRow(4) || with.GrayAt(badgeX, badgeY) != ink {
		t.Fatal("a linha de saúde deveria aparecer quando há um valor")
	}
}
