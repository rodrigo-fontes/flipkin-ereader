package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"sync/atomic"
	"testing"
	"time"
)

func TestModoAviaoEmAjustesMostraAjustando(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{settings: settingsNetwork, style: style, labels: translations["pt"],
		network: &deviceNetwork{state: [2]int{1, 1}, connected: 1},
	}
	antes := r.settingsCanvas(image.Rectangle{})
	r.wifiRadioBusy = true
	ocupado := r.settingsCanvas(image.Rectangle{})
	if bytes.Equal(antes.Pix, ocupado.Pix) {
		t.Fatal("o ajuste do rádio não mudou a tela de Conexão")
	}

	texto := "Ajustando…"
	x := networkAirplane.Min.X + 8 + 90 + 26
	baseline := networkAirplane.Min.Y + 106
	referencia := blank()
	write(referencia, style.settingsDetail, x, baseline, texto, muted)
	area := image.Rect(x, baseline-32, x+220, baseline+12)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if ocupado.GrayAt(x, y) != referencia.GrayAt(x, y) {
				t.Fatalf("Conexão não mostra %q indisponível em (%d,%d)", texto, x, y)
			}
		}
	}
}

func TestWiFiAtualizaConexaoDepoisDeLigarRadio(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	state := [2]int{1, 0}
	connectionReads := 0
	panel := &testDisplay{}
	r := reader{
		settings: settingsNetwork, style: style, labels: translations["pt"], panel: panel,
		network: &deviceNetwork{
			state: state,
			read:  func(_ context.Context, radio networkRadio) (int, error) { return state[radio], nil },
			write: func(_ context.Context, radio networkRadio, value int) error {
				state[radio] = value
				return nil
			},
			connection: func(context.Context) (bool, error) {
				connectionReads++
				return connectionReads >= 3, nil
			},
			disconnect: func(context.Context) error { return nil },
		},
	}
	if err := r.touchNetwork(ctx, networkWiFi.Min); err != nil {
		t.Fatal(err)
	}
	if r.network.connected != 0 || len(panel.renders) == 0 {
		t.Fatal("a tela deve aparecer antes de conectar à rede")
	}
	select {
	case result := <-r.wifiWork:
		if err := r.finishWiFiWork(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("a observação não confirmou a reconexão")
	}
	if r.network.connected != 1 || r.settingsNotice != "" || r.wifiWork != nil {
		t.Fatal("a tela não atualizou a conexão confirmada")
	}
}

func TestWiFiConfirmaAjustePeloEstadoDoRadio(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name       string
		oldReads   int
		commandErr error
		staysOff   bool
	}{
		{name: "confirmação atrasada", oldReads: 1},
		{name: "comando falha mas o rádio liga", commandErr: errors.New("resposta perdida")},
		{name: "rádio permanece desligado", commandErr: errors.New("ajuste recusado"), staysOff: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reads, requested := 0, 0
			r := reader{
				settings: settingsNetwork, style: style, labels: translations["pt"], panel: &testDisplay{},
				network: &deviceNetwork{
					state: [2]int{1, 0},
					read: func(_ context.Context, radio networkRadio) (int, error) {
						if radio == wirelessRadio {
							return 1, nil
						}
						reads++
						if test.staysOff || reads <= test.oldReads {
							return 0, nil
						}
						return requested, nil
					},
					write: func(_ context.Context, radio networkRadio, value int) error {
						if radio != wifiRadio || value != 1 {
							t.Fatalf("ajuste inesperado: rádio %d, valor %d", radio, value)
						}
						requested = value
						if test.staysOff {
							cancel()
						}
						return test.commandErr
					},
				},
			}
			if err := r.touchNetwork(ctx, networkWiFi.Min); err != nil {
				t.Fatal(err)
			}
			want, notice := 1, ""
			if test.staysOff {
				want, notice = 0, r.labels.network.failed
			}
			if r.network.state[wifiRadio] != want || r.settingsNotice != notice {
				t.Fatalf("Wi-Fi = %d, aviso = %q", r.network.state[wifiRadio], r.settingsNotice)
			}
		})
	}
}

func TestModoAviaoBloqueiaAjusteDiretoDoWiFi(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	state := [2]int{1, 1}
	writes := [2]int{}
	r := reader{
		settings: settingsReady, style: style, labels: translations["pt"], panel: &testDisplay{},
		network: &deviceNetwork{
			read: func(_ context.Context, radio networkRadio) (int, error) {
				return state[radio], nil
			},
			write: func(_ context.Context, radio networkRadio, value int) error {
				writes[radio]++
				state[radio] = value
				return nil
			},
		},
	}
	tap := func(point image.Point) {
		t.Helper()
		if err := r.touchSettings(context.Background(), point); err != nil {
			t.Fatal(err)
		}
	}
	tap(settingsNetworkArea.Min)
	tap(networkAirplane.Min)
	tap(networkWiFi.Min)
	if writes != [2]int{1, 0} || r.network.state[wirelessRadio] != 0 {
		t.Fatalf("modo avião: escritas %v, estado %v", writes, r.network.state)
	}
	tap(networkAirplane.Min)
	tap(networkWiFi.Min)
	if writes != [2]int{2, 1} || r.network.state != [2]int{1, 0} {
		t.Fatalf("Wi-Fi: escritas %v, estado %v", writes, r.network.state)
	}
}

func TestDesconectarFicaNoProprioBotao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"], settings: settingsNetwork,
		network: &deviceNetwork{state: [2]int{1, 1}, connected: 1, scan: func(context.Context) ([]wifiNetwork, error) { return nil, nil }},
	}
	before := r.settingsCanvas(image.Rectangle{})
	r.network.disconnect = func(context.Context) error { return nil }
	after := r.settingsCanvas(image.Rectangle{})
	touched := false
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if before.GrayAt(x, y) == after.GrayAt(x, y) {
				continue
			}
			if !image.Pt(x, y).In(networkDisconnect) {
				t.Fatalf("botão Desconectar alterou pixel fora da sua área em %d,%d", x, y)
			}
			touched = true
		}
	}
	if !touched {
		t.Fatal("botão Desconectar não foi desenhado")
	}
}

func TestConfirmacaoWiFiExplicaConsequenciaSemCortar(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for lang, labels := range translations {
		r := reader{style: style, labels: labels, settings: settingsDisconnectWiFi}
		if measure(style.settingsDetail, r.disconnectWiFiWarning()) > right-margin {
			t.Errorf("%s: explicação da desconexão não cabe na linha", lang)
		}
		canvas := r.settingsCanvas(image.Rectangle{})
		referencia := blank()
		write(referencia, style.settingsDetail, margin, 540, r.disconnectWiFiWarning(), muted)
		area := image.Rect(margin, 510, right, 556)
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				if canvas.GrayAt(x, y) != referencia.GrayAt(x, y) {
					t.Fatalf("%s: explicação diverge em (%d,%d)", lang, x, y)
				}
			}
		}
	}
}

func TestDesconectarWiFiExigeConfirmacaoComCancelar(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	desligou := make(chan struct{}, 1)
	var ligada atomic.Bool
	novaRede := func() *deviceNetwork {
		ligada.Store(true)
		return &deviceNetwork{
			state:      [2]int{1, 1},
			connected:  1,
			read:       func(_ context.Context, radio networkRadio) (int, error) { return 1, nil },
			connection: func(context.Context) (bool, error) { return ligada.Load(), nil },
			disconnect: func(context.Context) error {
				ligada.Store(false)
				desligou <- struct{}{}
				return nil
			},
		}
	}
	r := reader{settings: settingsNetwork, style: style, labels: translations["pt"], panel: &testDisplay{}, network: novaRede()}

	if err := r.touchNetwork(ctx, networkDisconnect.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsDisconnectWiFi {
		t.Fatalf("o primeiro toque deve abrir a confirmação, não desconectar: ajustes=%v", r.settings)
	}
	select {
	case <-desligou:
		t.Fatal("um só toque não pode desconectar o Wi-Fi")
	default:
	}
	if err := r.touchSettings(ctx, settingsCancelButton.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsNetwork {
		t.Fatalf("cancelar deve voltar à tela de rede: ajustes=%v", r.settings)
	}
	select {
	case <-desligou:
		t.Fatal("cancelar não pode desconectar")
	default:
	}

	if err := r.touchNetwork(ctx, networkDisconnect.Min); err != nil {
		t.Fatal(err)
	}
	if err := r.touchSettings(ctx, settingsConfirmButton.Min); err != nil {
		t.Fatal(err)
	}
	select {
	case <-desligou:
	case <-ctx.Done():
		t.Fatal("a confirmação não executou a desconexão")
	}
	if r.settings != settingsNetwork {
		t.Fatalf("a desconexão confirmada deve terminar na tela de rede: ajustes=%v", r.settings)
	}
	select {
	case result := <-r.wifiWork:
		if err := r.finishWiFiWork(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("o trabalho de desconexão não terminou")
	}
	if r.network.connected != 0 {
		t.Fatal("a tela deve refletir a rede desconectada")
	}
}
