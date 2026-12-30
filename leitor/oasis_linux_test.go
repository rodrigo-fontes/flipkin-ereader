package main

import (
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestOrientacaoPersistida(t *testing.T) {
	file := filepath.Join(t.TempDir(), "orientacao")
	if got := savedPortrait(file); got != "" {
		t.Fatalf("arquivo ausente: %q", got)
	}
	if err := savePortrait(file, "D"); err != nil {
		t.Fatal(err)
	}
	if got := savedPortrait(file); got != "D" {
		t.Fatalf("orientação salva: %q", got)
	}
	if err := os.WriteFile(file, []byte("L\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := savedPortrait(file); got != "" {
		t.Fatalf("orientação fora do retrato: %q", got)
	}
}

func TestOasisPortraitControls(t *testing.T) {
	if portraitFromInput(15) != "U" || portraitFromInput(16) != "D" || portraitFromInput(0) != "" {
		t.Fatal("apenas os dois valores de retrato do sensor devem orientar a página")
	}
	if pageDirection(keyForward, "U") != 1 || pageDirection(keyBack, "U") != -1 ||
		pageDirection(keyForward, "D") != -1 || pageDirection(keyBack, "D") != 1 {
		t.Fatal("botão superior deve avançar em ambas as posições")
	}

	limits := touchInfo{x: axis{0, 1263}, y: axis{0, 1679}}
	tap := image.Pt(100, 200)
	if point := logicalTouch(tap, limits, "U"); point != tap {
		t.Fatalf("orientação U: %v", point)
	}
	if point := logicalTouch(tap, limits, "D"); point != image.Pt(1163, 1479) {
		t.Fatalf("orientação D: %v", point)
	}
}

func TestRotacaoDoQuadroComInterfaceNativaPausada(t *testing.T) {
	for _, c := range []struct {
		logical, native string
		base, current   int
		flip            bool
	}{
		{"U", "U", 0, 0, false},
		{"D", "U", 0, 0, true},
		{"D", "U", 0, 2, false},
		{"U", "D", 2, 2, true},
		{"U", "D", 2, 0, false},
		{"D", "D", -1, -1, false},
		{"U", "D", -1, -1, true},
	} {
		if got := needsRotation(c.logical, c.native, c.base, c.current); got != c.flip {
			t.Errorf("%+v: rotação = %t", c, got)
		}
	}
}

func TestMultitouchRelease(t *testing.T) {
	var touch touchState
	touch.update(evAbs, absTracking, 10, true)
	touch.update(evAbs, absMTX, 120, true)
	touch.update(evAbs, absMTY, 300, true)
	if got := touch.update(evSync, synReport, 0, true); got != nil {
		t.Fatalf("o contato não deve abrir a Biblioteca: %v", got)
	}
	if got := touch.pressPoint(); got == nil || *got != image.Pt(120, 300) {
		t.Fatalf("confirmação no contato: %v", got)
	}
	if got := touch.pressPoint(); got != nil {
		t.Fatalf("confirmação repetida: %v", got)
	}
	touch.update(evAbs, absMTX, 140, true)
	touch.update(evAbs, absTracking, -1, true)
	point := touch.update(evSync, synReport, 0, true)
	if point == nil || *point != image.Pt(140, 300) {
		t.Fatalf("toque=%v", point)
	}
	if point := touch.update(evSync, synReport, 0, true); point != nil {
		t.Fatalf("toque repetido=%v", point)
	}
}

func TestNativeEntryOnProtectedKindle(t *testing.T) {
	dir := t.TempDir()
	flag := filepath.Join(dir, "protecao")
	t.Setenv("FLIPKIN_AUTOMATICO_COM_SENHA", "")
	if nativeEntryRequired(kindleProtected(flag)) {
		t.Fatal("sem senha, a entrada automática continua disponível")
	}
	if err := os.WriteFile(flag, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", "0", "sim"} {
		t.Setenv("FLIPKIN_AUTOMATICO_COM_SENHA", value)
		if !nativeEntryRequired(kindleProtected(flag)) {
			t.Fatalf("retomada sem autorização com opção %q", value)
		}
	}
	if !nativeEntryRequired(kindleProtected(filepath.Join(dir, "indisponivel", "protecao"))) {
		t.Fatal("estado desconhecido deve preservar a tela nativa")
	}
	t.Setenv("FLIPKIN_AUTOMATICO_COM_SENHA", "1")
	if nativeEntryRequired(kindleProtected(flag)) || !kindleProtected(flag) {
		t.Fatal("a preferência de entrada não pode mudar a detecção da senha")
	}
}

func TestAutomaticEntryStopsBeforeDisplayOnProtectedKindle(t *testing.T) {
	t.Setenv("FLIPKIN_AUTOMATICO_COM_SENHA", "0")
	if !kindleProtected(kindlePasswordMarker) {
		t.Skip("o teste exige marcador ou diretório de sistema indisponível")
	}
	if err := runOasis(t.Context(), &reader{automatic: true}, t.TempDir(), "automatico", "", ""); err != nil {
		t.Fatal(err)
	}
}
