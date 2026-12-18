package main

import (
	"context"
	"errors"
	"image"
	"testing"
)

func TestIluminacaoUsaEstadoDoAparelho(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	level, auto, writes := 22, 0, 0
	fail := false
	r := reader{
		settings: settingsReady, style: style, labels: translations["pt"], panel: &testDisplay{},
		lighting: &deviceLighting{
			read: func(_ context.Context, property lightProperty) (int, error) {
				if property == frontlightAuto {
					return auto, nil
				}
				return level, nil
			},
			write: func(_ context.Context, property lightProperty, value int) error {
				writes++
				if fail {
					return errors.New("firmware recusou o ajuste")
				}
				if property == frontlightAuto {
					auto = value
				} else {
					level = value
				}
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
	tap(settingsLight.Min)
	if r.settings != settingsLighting || r.lighting.level != 22 || r.lighting.auto != 0 {
		t.Fatalf("estado ao abrir: %v, nível %d, auto %d", r.settings, r.lighting.level, r.lighting.auto)
	}
	tap(lightIncrease.Min)
	tap(lightIncrease.Min)
	tap(lightIncrease.Min)
	if r.lighting.level != 24 || writes != 2 {
		t.Fatalf("limite superior: nível %d, %d escritas", r.lighting.level, writes)
	}
	tap(lightAuto.Min)
	if r.lighting.auto != 1 {
		t.Fatal("estado do automático não foi atualizado")
	}
	fail = true
	tap(lightDecrease.Min)
	if r.lighting.level != 24 || r.settingsNotice != r.labels.lighting.failed {
		t.Fatalf("falha: nível %d, aviso %q", r.lighting.level, r.settingsNotice)
	}
	tap(footerArea.Min)
	auto = -1
	tap(settingsLight.Min)
	tap(lightAuto.Min)
	if writes != 4 || r.lighting.auto != -1 {
		t.Fatalf("automático indisponível: %d escritas, valor %d", writes, r.lighting.auto)
	}
}
