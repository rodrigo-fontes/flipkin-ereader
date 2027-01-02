package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/math/fixed"
)

func TestFontesDoReaderAbremEmTodosOsTamanhos(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for index, family := range bookFaces {
		t.Run(family.name, func(t *testing.T) {
			for _, size := range bookSizes {
				for _, intensity := range []int{0, 4} {
					options := readingOptions{Family: index, Size: size, Intensity: intensity}
					face, stroke, closeFace, err := options.openFace(style)
					if err != nil {
						t.Fatal(err)
					}
					for _, char := range "Ágil, café, ação e avó." {
						_, _, _, advance, ok := face.Glyph(fixed.P(0, size), char)
						if !ok || advance <= 0 {
							t.Errorf("glifo %q indisponível no tamanho %d, intensidade %d", char, size, intensity)
						}
					}
					closeFace()
					if stroke < 0 || stroke > 4 {
						t.Fatalf("intensidade inválida: %d", stroke)
					}
				}
			}
		})
	}
}

func TestTipografiaPreservaAncoraEPreferencias(t *testing.T) {
	ctx := context.Background()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	paragraph := strings.Repeat("A leitura continua na mesma palavra. ", 320)
	volume := &book{key: "livro", length: len(paragraph), chapters: []chapter{{
		href: "capitulo.xhtml", paragraphs: []string{paragraph},
	}}}
	data := t.TempDir()
	state := filepath.Join(data, "integracao", "estado.json")
	device := pairedDevice{
		DeviceID:   "ACDEFGHJK7",
		Account:    "c_1234567890abcdef",
		Token:      "fkd_teste",
		BookSecret: strings.Repeat("a", 64),
	}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	r := reader{data: data, integrationSync: client, style: style, labels: translations["pt"], panel: &testDisplay{}}
	r.loadBook("livro.epub", volume)
	r.reading = true
	r.current = len(r.pages) / 2
	r.viewAnchor = r.pages[r.current].start
	r.readingPending = true
	if err := r.saveReading(); err != nil {
		t.Fatal(err)
	}
	if err := r.setAutoSync(true); err != nil {
		t.Fatal(err)
	}
	if err := r.setDeviceOptions(deviceOptions{ShowClock: true}); err != nil {
		t.Fatal(err)
	}
	original := r.activeAnchor()
	originalPages := len(r.pages)
	before, err := os.ReadFile(r.position)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.startTypography(ctx); err != nil {
		t.Fatal(err)
	}
	if !r.panel.(*testDisplay).renders[0] {
		t.Fatal("abrir tipografia exige refresco completo")
	}
	defer func() {
		for _, release := range r.closeSamples {
			release()
		}
		if r.closeBookFace != nil {
			r.closeBookFace()
		}
	}()
	options := readingOptions{Family: 3, Size: 96, Align: alignRight, Intensity: 4, Spacing: 2, Margins: 2}
	if err := r.changeReadingOptions(ctx, options); err != nil {
		t.Fatal(err)
	}
	if len(r.pages) != originalPages || r.activeAnchor() != original || r.typographyOptions() != options {
		t.Fatalf("a prévia deve preservar as páginas e a âncora: %d/%d, %+v", r.current, len(r.pages), r.activeAnchor())
	}
	if err := r.finishTypography(ctx, false); err != nil {
		t.Fatal(err)
	}
	if len(r.pages) != originalPages || r.activeAnchor() != original || r.readingOptions != defaultReadingOptions {
		t.Fatal("cancelar não restaurou as opções e a posição")
	}
	if err := r.startTypography(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.changeReadingOptions(ctx, options); err != nil {
		t.Fatal(err)
	}
	if err := r.finishTypography(ctx, true); err != nil {
		t.Fatal(err)
	}
	if len(r.pages) <= originalPages || r.activeAnchor() != original || r.current != findPage(r.pages, volume.chapters, original) {
		t.Fatal("a paginação aplicada deve preservar a âncora")
	}
	after, err := os.ReadFile(r.position)
	if err != nil || string(after) != string(before) {
		t.Fatalf("alteração do arquivo de posição: %v", err)
	}
	if prefs := loadReaderPreferences(r.data); prefs.Reading != options || !prefs.AutoSync ||
		prefs.AutoSyncAccount != device.Account || prefs.AutoSyncDevice != device.DeviceID || !prefs.Device.ShowClock {
		t.Fatalf("preferências salvas incorretamente: %+v", prefs)
	}
}
