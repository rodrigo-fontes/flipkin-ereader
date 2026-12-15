package main

import (
	"context"
	"image"
	"testing"
)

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
