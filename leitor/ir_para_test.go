package main

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/font/basicfont"
)

func TestIrParaPelaTelaSalvaAPaginaEAAncora(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("Capítulo de teste com várias palavras para a leitura. ", 12)
	section := chapter{href: "capitulo.xhtml"}
	for range 16 {
		section.paragraphs = append(section.paragraphs, text)
	}
	volume := &book{title: "Leitura", key: "teste", chapters: []chapter{section}, length: 16 * (len(text) + 1)}
	r := reader{style: style, labels: translations["pt"], data: t.TempDir(), panel: &testDisplay{}, reading: true}
	r.loadBook("livro.epub", volume)
	ctx := context.Background()
	tap := func(at image.Point) {
		t.Helper()
		if exit, err := r.touch(ctx, at); err != nil || exit {
			t.Fatalf("toque: exit=%t, erro=%v", exit, err)
		}
	}
	key := func(want string) image.Point {
		var point image.Point
		jumpKeys(func(label string, area image.Rectangle) {
			if label == want {
				point = area.Min
			}
		})
		return point
	}
	tap(readingJumpButton.Min)
	tap(key("0"))
	tap(jumpConfirm.Min)
	if r.settings != settingsJump || !r.readingJump.invalid {
		t.Fatal("página zero deve manter a janela aberta")
	}
	tap(key("⌫"))
	tap(key("2"))
	tap(jumpConfirm.Min)
	if r.settings != settingsClosed || r.current != 1 || r.saved != 1 {
		t.Fatal("o salto para a página 2 deve ser confirmado e salvo")
	}
	// Choose a text percentage that lies inside the currently saved page.
	start := int(r.pages[1].progress)
	end := int(r.pages[2].progress)
	target := readingProgress((start + end) / 2)
	chapter, expected, _ := volume.anchorForProgress(target)
	if findPageInChapter(r.pages, chapter, expected) != r.current || expected == r.activeAnchor() {
		t.Fatal("o caso precisa exercitar a gravação dentro da página já salva")
	}
	tap(readingJumpButton.Min)
	tap(jumpPercentMode.Min)
	r.readingJump.value = fmt.Sprintf("%d.%02d", target/100, target%100)
	tap(jumpConfirm.Min)
	saved, err := loadAnchor(filepath.Join(r.data, "teste.json"))
	if err != nil || r.current != 1 || saved != expected {
		t.Fatalf("âncora salva=%+v, esperada=%+v, erro=%v", saved, expected, err)
	}
	tap(readingJumpButton.Min)
	tap(jumpPercentMode.Min)
	for _, digit := range "100" {
		tap(key(string(digit)))
	}
	tap(jumpConfirm.Min)
	if r.current != len(r.pages)-1 {
		t.Fatal("100% deve levar à última página")
	}
	tap(readingJumpButton.Min)
	tap(jumpCancel.Min)
	if r.current != len(r.pages)-1 || r.settings != settingsClosed {
		t.Fatal("cancelar deve preservar a página")
	}
	tap(readingJumpButton.Min)
	tap(jumpReturn.Min)
	saved, err = loadAnchor(filepath.Join(r.data, "teste.json"))
	if err != nil || saved != expected || r.activeAnchor() != expected || r.jumpOrigin != nil {
		t.Fatalf("o retorno deve gravar a âncora anterior dentro da página: %+v, %v", saved, err)
	}
}

func TestComposicaoRespeitaHifenDiscricionarioEAcumulaRecuoUmaVez(t *testing.T) {
	rows := wrapStyled(basicfont.Face7x13, "pala\u00advras", 35, 0, 0)
	if len(rows) != 2 || rows[0].text != "pala-" || rows[1].text != "vras" || rows[1].at.Byte != len("pala\u00ad") {
		t.Fatalf("quebra no hífen discricionário: %+v", rows)
	}
	unbroken := wrapStyled(basicfont.Face7x13, "pala\u00advras", 90, 0, 0)
	if len(unbroken) != 1 || unbroken[0].text != "palavras" {
		t.Fatalf("hífen fora da quebra: %+v", unbroken)
	}
	indented := wrapStyled(basicfont.Face7x13, "uma nova linha com texto", 75, 18, 0)
	if len(indented) < 2 || indented[0].indent != 18 || indented[1].indent != 0 {
		t.Fatalf("recuo do parágrafo: %+v", indented)
	}
}

func TestPorcentagemAceitaDuasCasasERejeitaForaDaFaixa(t *testing.T) {
	for input, want := range map[string]readingProgress{"0": 0, "25.5": 2550, "99.99": 9999, "100.00": 10000} {
		if got, ok := parseJumpPercent(input); !ok || got != want {
			t.Errorf("%s: %d, %t", input, got, ok)
		}
	}
	for _, input := range []string{"", "-1", "100.01", "101", "4.004", "51.", "x"} {
		if _, ok := parseJumpPercent(input); ok {
			t.Errorf("valor inválido aceito: %q", input)
		}
	}
}
