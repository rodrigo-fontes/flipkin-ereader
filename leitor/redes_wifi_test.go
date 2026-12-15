package main

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestListaWiFiExtraiSomenteRedesValidas(t *testing.T) {
	raw := `0:{ essid="Casa 2G" unknown="{field}" known="yes" connected="no" }
1:{ essid="Casa 2G" known="no" connected="yes" }
2:{ essid="José \"Rede\"" known="no" }
3:{ essid="" known="yes" }
4:{ essid="quebra\nlinha" known="yes" }`
	networks, err := parseOasisWiFiNetworks(raw)
	want := []wifiNetwork{{name: "Casa 2G", saved: true, connected: true}, {name: `José "Rede"`}}
	if err != nil || !reflect.DeepEqual(networks, want) {
		t.Fatalf("redes: %+v, erro %v", networks, err)
	}
	if _, err := parseOasisWiFiNetworks("unexpected reply"); err == nil {
		t.Fatal("resposta inválida virou lista vazia")
	}
}

func TestListaWiFiMostraEsperaEConectaRedeSalva(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	scanStarted := make(chan struct{})
	allowResults := make(chan struct{})
	var connected string
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, settings: settingsNetwork,
		network: &deviceNetwork{state: [2]int{1, 1},
			scan: func(ctx context.Context) ([]wifiNetwork, error) {
				close(scanStarted)
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-allowResults:
					return []wifiNetwork{{name: "Salva", saved: true}, {name: "Nova"}}, nil
				}
			},
			connect: func(_ context.Context, name string) error { connected = name; return nil },
		},
	}
	if err := r.touchNetwork(ctx, networkBrowse.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsWiFiNetworks || r.settingsNotice != r.wifiWords().scanning || r.wifiWork == nil {
		t.Fatal("busca sem retorno visual enquanto o aparelho procura")
	}
	select {
	case <-scanStarted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	close(allowResults)
	waitWork := func() {
		t.Helper()
		select {
		case result := <-r.wifiWork:
			if err := r.finishWiFiWork(ctx, result, true); err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	waitWork()
	if err := r.touchWiFiNetworks(ctx, wifiRow(1).Min); err != nil {
		t.Fatal(err)
	}
	if r.settingsNotice != r.wifiWords().setup || connected != "" {
		t.Fatal("uma rede nova deveria indicar onde cadastrar")
	}
	if err := r.touchWiFiNetworks(ctx, wifiRow(0).Min); err != nil {
		t.Fatal(err)
	}
	if r.settingsNotice != r.wifiWords().connecting {
		t.Fatal("falta feedback para a conexão")
	}
	waitWork()
	if connected != "Salva" || r.settings != settingsNetwork || r.network.connected != 1 {
		t.Fatal("a rede salva não foi confirmada")
	}
	r.settings = settingsWiFiNetworks
	if err := r.finishWiFiWork(ctx, wifiResult{err: errors.New("interface indisponível")}, true); err != nil {
		t.Fatal(err)
	}
	if r.settingsNotice != r.wifiWords().scanFailed {
		t.Fatal("falha de busca sem mensagem específica")
	}
}

func TestRedesAlternativasPreservamPerfilSalvo(t *testing.T) {
	scan := "bssid / frequency / signal level / flags / ssid\n00:11:22:33:44:55\t2412\t-59\t[WPA2-PSK-CCMP][ESS]\tCasa 2G\n01:11:22:33:44:55\t2412\t-71\t[ESS]\tCasa 2G\n03:11:22:33:44:55\t2412\t-79\t[ESS]\tCaf\\xc3\\xa9\n"
	saved := "network id / ssid / bssid / flags\n3\tCasa 2G\tany\t[CURRENT]\n"
	networks, err := parseSupplicantNetworks(scan, saved)
	want := []wifiNetwork{{name: "Casa 2G", saved: true, connected: true}, {name: "Café"}}
	if err != nil || !reflect.DeepEqual(networks, want) {
		t.Fatalf("redes: %+v, erro %v", networks, err)
	}
}

func TestStatusDoPerfilNaoSubstituiAssociacaoWiFi(t *testing.T) {
	name, connected, known := supplicantAssociation("ssid=Casa\nwpa_state=DISCONNECTED\n")
	if name != "" || connected || !known {
		t.Fatalf("associação desligada: %q, %t, %t", name, connected, known)
	}
	name, connected, known = supplicantAssociation("ssid=Caf\\xc3\\xa9\nwpa_state=COMPLETED\n")
	if name != "Café" || !connected || !known {
		t.Fatalf("associação ativa: %q, %t, %t", name, connected, known)
	}
}

func TestWiFiDesconectaEReconectaSemApagarPerfil(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	associated := true
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, settings: settingsNetwork,
		network: &deviceNetwork{state: [2]int{1, 1}, connected: 1,
			connection: func(context.Context) (bool, error) { return associated, nil },
			disconnect: func(context.Context) error { associated = false; return nil },
			scan: func(context.Context) ([]wifiNetwork, error) {
				return []wifiNetwork{{name: "Casa", saved: true, connected: associated}}, nil
			},
			connect: func(_ context.Context, name string) error { associated = name == "Casa"; return nil },
		},
	}
	finish := func() {
		t.Helper()
		select {
		case result := <-r.wifiWork:
			if err := r.finishWiFiWork(ctx, result, true); err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if err := r.touchNetwork(ctx, networkDisconnect.Min); err != nil {
		t.Fatal(err)
	}
	if !r.wifiDisconnecting || r.settingsNotice != r.wifiWords().disconnecting {
		t.Fatal("faltou feedback durante a desconexão")
	}
	finish()
	if r.network.connected != 0 || r.settingsNotice != "" {
		t.Fatal("a desconexão confirmada não atualizou a tela")
	}
	if err := r.touchNetwork(ctx, networkBrowse.Min); err != nil {
		t.Fatal(err)
	}
	finish()
	if len(r.wifiNetworks) != 1 || !r.wifiNetworks[0].saved || r.wifiNetworks[0].connected {
		t.Fatalf("rede após desconectar: %+v", r.wifiNetworks)
	}
	if err := r.touchWiFiNetworks(ctx, wifiRow(0).Min); err != nil {
		t.Fatal(err)
	}
	finish()
	if r.settings != settingsNetwork || r.network.connected != 1 {
		t.Fatal("a conexão confirmada não voltou à tela de conectividade")
	}
}

func TestCartaoRapidoWiFiAbreBuscaSemAlterarRadio(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{}, settings: settingsQuick,
		network: &deviceNetwork{state: [2]int{1, 1}, scan: func(context.Context) ([]wifiNetwork, error) { return nil, nil },
			write: func(context.Context, networkRadio, int) error { t.Error("cartão Wi-Fi alterou o rádio"); return nil },
		},
	}
	if err := r.touchQuick(ctx, quickWiFi.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsWiFiNetworks || r.settingsNotice != r.wifiWords().scanning {
		t.Fatal("cartão Wi-Fi não abriu a busca")
	}
	select {
	case result := <-r.wifiWork:
		if err := r.finishWiFiWork(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
