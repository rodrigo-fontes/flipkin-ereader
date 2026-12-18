package main

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
)

type positionNoticeDisplay struct {
	testDisplay
	regions []image.Rectangle
	paints  []*image.Gray
}

func (d *positionNoticeDisplay) showRegion(_ context.Context, frame *image.Gray, area image.Rectangle) error {
	d.regions = append(d.regions, area)
	d.paints = append(d.paints, frame)
	return nil
}

func TestLeituraAvisaFalhaAoSalvarETentaNovamente(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	// Uma pasta no lugar do destino faz o rename falhar, sem depender
	// de permissões do processo ou de esgotar disco do aparelho.
	position := filepath.Join(t.TempDir(), "posicao.json")
	if err := os.Mkdir(position, 0700); err != nil {
		t.Fatal(err)
	}
	pages := []page{
		{start: anchor{Chapter: "capitulo.xhtml", Paragraph: 1}},
		{start: anchor{Chapter: "capitulo.xhtml", Paragraph: 2}},
		{start: anchor{Chapter: "capitulo.xhtml", Paragraph: 3}},
		{start: anchor{Chapter: "capitulo.xhtml", Paragraph: 4}},
	}
	panel := &positionNoticeDisplay{}
	r := reader{
		book: &book{title: "Livro", chapters: []chapter{{title: "Capítulo"}}}, pages: pages, style: style, labels: translations["pt"],
		panel: panel, position: position, reading: true, settingsNotice: "aviso de conexão",
	}
	ctx := context.Background()
	next := image.Pt(width-10, bodyArea.Min.Y+40)
	tap := func(point image.Point) {
		t.Helper()
		if exit, err := r.touch(ctx, point); exit || err != nil {
			t.Fatalf("toque em %v: saída=%t, erro=%v", point, exit, err)
		}
	}
	tap(next)
	if r.current != 1 || r.saved != 0 || !r.readingPending || r.settingsNotice != "aviso de conexão" {
		t.Fatalf("perdeu posição ou aviso independente: atual=%d, salva=%d, pendente=%t, ajustes=%q", r.current, r.saved, r.readingPending, r.settingsNotice)
	}
	if len(panel.regions) != 1 {
		t.Fatalf("primeira falha não redesenhou a área do aviso: %v", panel.regions)
	}
	area := panel.regions[0]
	if area.Empty() || area.Overlaps(bodyArea) || area.Overlaps(footerArea) || area.Overlaps(readingJumpButton) {
		t.Fatalf("o aviso interfere com texto ou comandos: %v", area)
	}
	hasInk := func(frame *image.Gray) bool {
		t.Helper()
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				if frame.GrayAt(x, y) != white {
					return true
				}
			}
		}
		return false
	}
	if !hasInk(panel.paints[0]) || !hasInk(r.readingCanvas(false)) {
		t.Fatal("aviso ausente após a falha ou perdido no quadro completo")
	}
	tap(next)
	if r.current != 2 || !r.readingPending || len(panel.regions) != 1 {
		t.Fatal("falha recorrente mudou a leitura ou redesenhou o mesmo aviso à parte")
	}
	tap(footerArea.Min)
	tap(resumeArea.Min)
	if !r.reading || r.current != 2 || r.activeAnchor() != pages[2].start || !hasInk(r.readingCanvas(false)) {
		t.Fatal("sair e retomar deve manter a âncora em memória e o aviso")
	}
	if err := os.Remove(position); err != nil {
		t.Fatal(err)
	}
	tap(next)
	if got, err := loadAnchor(position); err != nil || got != pages[3].start || r.readingPending {
		t.Fatalf("posição não recuperada: âncora=%+v, pendente=%t, erro=%v", got, r.readingPending, err)
	}
	if len(panel.regions) != 2 || panel.regions[1] != area || hasInk(panel.paints[1]) || hasInk(r.readingCanvas(false)) {
		t.Fatal("recuperação não retirou o aviso da tela imediatamente")
	}
}

func TestBibliotecaRetomaMesmoLivroComPosicaoNaoSalva(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	first, second := filepath.Join(dir, "atual.epub"), filepath.Join(dir, "outro.epub")
	position := filepath.Join(dir, "atual.json")
	if err := os.Mkdir(position, 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	at := anchor{Chapter: "capitulo.xhtml", Paragraph: 2}
	r := reader{
		book: &book{key: "atual"}, bookPath: first, pages: []page{{}, {start: at}},
		position: position, current: 1, viewAnchor: at, readingPending: true,
		style: style, labels: translations["pt"], panel: &testDisplay{},
		shelf: &shelf{dir: dir, data: dir, books: []shelfBook{
			{key: "atual", path: first, pages: 2, counted: true, countedLayout: defaultReadingOptions.pageLayout()},
			{key: "outro", path: second},
		}},
	}
	for _, deferred := range []bool{false, true} {
		r.deferManualResume = deferred
		if err := r.openShelfBook(ctx, 1); err != nil {
			t.Fatal(err)
		}
		if r.reading || r.bookPath != first || r.bookOpen != nil || r.current != 1 || !r.readingSaveFailed {
			t.Fatal("trocar de livro não pode descartar a posição ainda não salva")
		}
	}
	if err := r.openShelfBook(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if !r.reading || r.current != 1 || r.activeAnchor() != at || !r.readingSaveFailed {
		t.Fatal("reabrir o EPUB em memória deve manter a posição e o aviso")
	}
}

func TestTextoDoAvisoCabeNaFaixaNosTresIdiomas(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for language, labels := range translations {
		if size := measure(style.settingsDetail, readingSaveStatus(labels)); size > readingSaveStatusArea.Dx() {
			t.Errorf("aviso em %s excede a área: %d > %d", language, size, readingSaveStatusArea.Dx())
		}
	}
}
