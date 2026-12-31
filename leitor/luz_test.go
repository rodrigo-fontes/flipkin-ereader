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

// flipkin#1933: bordas de disponibilidade da luz — propriedade ausente ou inválida, serviço
// indisponível, tempo esgotado e retomada. Tudo simulado: nenhuma escrita acontece de verdade.
func TestIluminacaoDisponibilidade(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	novoReader := func(read func(context.Context, lightProperty) (int, error)) (*reader, *int) {
		writes := new(int)
		return &reader{
			settings: settingsReady, style: style, labels: translations["pt"], panel: &testDisplay{},
			lighting: &deviceLighting{
				read: read,
				write: func(context.Context, lightProperty, int) error {
					*writes++
					return nil
				},
			},
		}, writes
	}
	_, _, trilho := lightControls(lightLevelArea)
	centroTrilho := image.Pt((trilho.Min.X+trilho.Max.X)/2, (trilho.Min.Y+trilho.Max.Y)/2)
	toquesNivel := []image.Point{lightIncrease.Min, lightDecrease.Min, centroTrilho}
	toque := func(t *testing.T, r *reader, point image.Point, nome string) {
		t.Helper()
		if err := r.touchLighting(context.Background(), point); err != nil {
			t.Fatalf("%s: toque retornou erro %v", nome, err)
		}
	}
	falha := errors.New("lipc não responde")
	casos := []struct {
		nome string
		read func(context.Context, lightProperty) (int, error)
	}{
		{"propriedade ausente", func(context.Context, lightProperty) (int, error) { return 0, falha }},
		{"serviço indisponível", func(context.Context, lightProperty) (int, error) { return 0, errors.New("service not running") }},
		{"tempo esgotado", func(context.Context, lightProperty) (int, error) { return 0, context.DeadlineExceeded }},
	}
	for _, tc := range casos {
		t.Run(tc.nome, func(t *testing.T) {
			r, writes := novoReader(tc.read)
			r.lighting.refresh(context.Background())
			if r.lighting.level != -1 || r.lighting.auto != -1 {
				t.Fatalf("leitura indisponível: nível %d, automático %d", r.lighting.level, r.lighting.auto)
			}
			for _, point := range append(toquesNivel, lightAuto.Min) {
				toque(t, r, point, tc.nome)
			}
			if *writes != 0 {
				t.Fatalf("%s: %d escritas com a propriedade indisponível", tc.nome, *writes)
			}
		})
	}
	for _, tc := range []struct {
		nome  string
		nivel int
	}{
		{"nível acima da faixa", frontlightMax + 1},
		{"nível negativo", -2},
	} {
		t.Run(tc.nome, func(t *testing.T) {
			r, writes := novoReader(func(_ context.Context, p lightProperty) (int, error) {
				if p == frontlightAuto {
					return 1, nil
				}
				return tc.nivel, nil
			})
			r.lighting.refresh(context.Background())
			if r.lighting.level != -1 || r.lighting.auto != 1 {
				t.Fatalf("nível inválido: nível %d, automático %d", r.lighting.level, r.lighting.auto)
			}
			for _, point := range toquesNivel {
				toque(t, r, point, tc.nome)
			}
			if *writes != 0 {
				t.Fatalf("%s: %d escritas no nível indisponível", tc.nome, *writes)
			}
			toque(t, r, lightAuto.Min, tc.nome)
			if *writes != 1 {
				t.Fatalf("%s: automático válido ficou indisponível (%d escritas)", tc.nome, *writes)
			}
		})
	}
	t.Run("automático fora da faixa", func(t *testing.T) {
		r, writes := novoReader(func(_ context.Context, p lightProperty) (int, error) {
			if p == frontlightAuto {
				return 2, nil
			}
			return 10, nil
		})
		r.lighting.refresh(context.Background())
		if r.lighting.level != 10 || r.lighting.auto != -1 {
			t.Fatalf("automático inválido: nível %d, automático %d", r.lighting.level, r.lighting.auto)
		}
		toque(t, r, lightAuto.Min, "automático fora da faixa")
		if *writes != 0 {
			t.Fatalf("automático indisponível escreveu %d vez(es)", *writes)
		}
		toque(t, r, lightIncrease.Min, "automático fora da faixa")
		if *writes != 1 {
			t.Fatalf("nível válido ficou indisponível (%d escritas)", *writes)
		}
	})
	// faixa válida nos limites: 0 e o máximo são níveis legítimos, não indisponibilidade
	for _, level := range []int{0, frontlightMax} {
		r, _ := novoReader(func(_ context.Context, p lightProperty) (int, error) {
			if p == frontlightAuto {
				return 0, nil
			}
			return level, nil
		})
		r.lighting.refresh(context.Background())
		if r.lighting.level != level {
			t.Errorf("nível válido %d virou %d", level, r.lighting.level)
		}
	}
}

// flipkin#1933: retomada — a propriedade falha (como no descanso ou na subida do powerd) e o
// refresh posterior recupera o controle quando ela volta, sem reiniciar o Reader.
func TestIluminacaoRetomada(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	up := false
	level, auto, writes := 12, 0, 0
	r := reader{
		settings: settingsReady, style: style, labels: translations["pt"], panel: &testDisplay{},
		lighting: &deviceLighting{
			read: func(_ context.Context, p lightProperty) (int, error) {
				if !up {
					return 0, errors.New("powerd ainda não subiu")
				}
				if p == frontlightAuto {
					return auto, nil
				}
				return level, nil
			},
			write: func(_ context.Context, p lightProperty, value int) error {
				writes++
				if p == frontlightAuto {
					auto = value
				} else {
					level = value
				}
				return nil
			},
		},
	}
	r.lighting.refresh(context.Background())
	if r.lighting.level != -1 {
		t.Fatalf("antes da retomada: nível %d", r.lighting.level)
	}
	if err := r.touchLighting(context.Background(), lightIncrease.Min); err != nil || writes != 0 {
		t.Fatalf("toque indisponível: erro %v, %d escritas", err, writes)
	}
	up = true
	r.lighting.refresh(context.Background())
	if r.lighting.level != 12 {
		t.Fatalf("depois da retomada: nível %d", r.lighting.level)
	}
	// com o powerd de volta o caminho de escrita passa pela confirmação; aqui o painel é o de
	// teste (não nativo), então a escrita é direta e o valor é relido do aparelho
	if err := r.changeLighting(context.Background(), image.Rectangle{}, frontlightLevel, 13); err != nil {
		t.Fatal(err)
	}
	if writes != 1 {
		t.Fatalf("escrita na retomada: %d", writes)
	}
}
