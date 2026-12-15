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
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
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
