package main

import (
	"context"
	"image"
	"testing"
)

func TestTecladoCompartilhadoCobreCaracteresEAlvos(t *testing.T) {
	covered := map[byte]bool{' ': true}
	for _, k := range []keyboard{{}, {upper: true}, {symbols: true}} {
		areas := []image.Rectangle{keySpace, keyErase, keyShift, keySymbols}
		k.keys(func(label string, area image.Rectangle) {
			if area.Dx() < 106 || area.Dy() < 106 || !area.In(keyboardArea) {
				t.Fatalf("alvo de %q: %v", label, area)
			}
			for _, other := range areas {
				if area.Overlaps(other) {
					t.Fatalf("sobreposição %v / %v", area, other)
				}
			}
			areas = append(areas, area)
			hit, char := k.keyAt(area.Min)
			if hit != area || char != label[0] {
				t.Fatalf("toque em %q: %q", label, char)
			}
			covered[char] = true
		})
	}
	for char := byte(32); char <= 126; char++ {
		if !covered[char] {
			t.Fatalf("falta %q no teclado", char)
		}
	}
}

func TestBuscaIgnoraAcentosECaixaEmTituloEAutor(t *testing.T) {
	s := shelf{books: []shelfBook{{title: "Ação", author: "Fiódor"}, {title: "Outros"}}, query: "ACAO fiodor"}
	if got := s.matchingBooks(); len(got) != 1 || got[0] != 0 {
		t.Fatalf("resultado: %v", got)
	}
}

func TestRedesOrdenaGruposEPreservaAlvos(t *testing.T) {
	r := reader{settings: settingsWiFiNetworks, network: &deviceNetwork{}}
	result := wifiResult{networks: []wifiNetwork{{name: "A"}, {name: "B", saved: true}, {name: "C", connected: true}, {name: "D"}, {name: "E"}, {name: "F"}, {name: "G"}}}
	if err := r.finishWiFiWork(context.Background(), result, false); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"C", "B", "A", "D", "E", "F", "G"} {
		if r.wifiNetworks[i].name != want {
			t.Fatalf("ordem incorreta em %d", i)
		}
	}
	for i, y := range []int{240, 428, 616, 744, 872, 1000} {
		if r.wifiRow(i).Min.Y != y {
			t.Fatalf("rede %d, alvo %v", i, r.wifiRow(i))
		}
	}
	r.wifiPage = 1
	if r.wifiRow(0).Min.Y != 240 {
		t.Fatal("cabeçalho da página seguinte")
	}
}
