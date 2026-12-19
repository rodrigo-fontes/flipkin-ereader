package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"slices"

	"testing"
)

func TestCapaDaBibliotecaPreservaProporcao(t *testing.T) {
	sizes := []image.Point{image.Pt(563, 931), image.Pt(450, 726), image.Pt(700, 500), image.Pt(640, 640)}
	for _, source := range sizes {
		art := image.NewGray(image.Rectangle{Max: source})
		for _, limits := range []image.Point{shelfPanelCover.Size(), image.Pt(shelfSlotCoverWidth, shelfSlotCoverHeight)} {
			fitted := fitShelfCover(art, limits).Bounds().Size()
			if fitted.X > limits.X || fitted.Y > limits.Y {
				t.Fatalf("capa %v excedeu a área %v: %v", source, limits, fitted)
			}
			// The fitted size rounds at most one dimension down by one pixel.
			if delta := absSetting(fitted.X*source.Y - fitted.Y*source.X); delta >= max(source.X, source.Y) {
				t.Fatalf("capa %v foi deformada para %v com limite %v", source, fitted, limits)
			}
		}
	}
}

func TestCapaGeradaDaBibliotecaNaoAlongaAMoldura(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, bounds := range []image.Rectangle{shelfPanelCover, image.Rect(94, 830, 284, 1090)} {
		canvas := blank()
		paintShelfCover(canvas, style, "Um livro sem capa", nil, bounds, false)
		center := (bounds.Min.X + bounds.Max.X) / 2
		top := bounds.Max.Y - min(bounds.Dx(), bounds.Dy()*2/3)*3/2
		if canvas.GrayAt(center, top-2) != ink || canvas.GrayAt(center, top-3) != white {
			t.Fatalf("moldura alterna fora da proporção 2:3 na área %v", bounds)
		}
	}
}

func TestEngrenagemNativaPreservaContornoESelecao(t *testing.T) {
	center := image.Pt(settingsGearSize/2, settingsGearSize/2)
	if settingsGearMask.Bounds().Size() != image.Pt(51, 51) || settingsGearMask.AlphaAt(center.X, center.Y).A != 0 {
		t.Fatal("a engrenagem precisa caber no desenho original e ter centro vazado")
	}
	smoothed := false
	for _, opacity := range settingsGearMask.Pix {
		if opacity > 0 && opacity < 255 {
			smoothed = true
			break
		}
	}
	if !smoothed {
		t.Fatal("o contorno da engrenagem não foi suavizado")
	}
	for _, sample := range []struct{ surface, glyph color.Gray }{
		{white, ink}, {ink, white},
	} {
		canvas := image.NewGray(image.Rect(0, 0, 60, 60))
		rect(canvas, canvas.Bounds(), sample.surface)
		origin := image.Pt(4, 4)
		paintSettingsGear(canvas, origin, sample.glyph)
		if canvas.GrayAt(origin.X+center.X, origin.Y+center.Y) != sample.surface ||
			canvas.GrayAt(origin.X+center.X, origin.Y+10) != sample.glyph {
			t.Fatal("o centro vazado e o contraste precisam funcionar nos dois estados")
		}
	}
}

func TestEngrenagemAlinhadaAoCabecalho(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	screen := paintShelf(style, translations["pt"], &shelf{}, "", shelfReady, -1, false, false)
	button := shelfSettings
	top, bottom := button.Max.Y, button.Min.Y
	for y := button.Min.Y; y < button.Max.Y; y++ {
		for x := button.Min.X; x < button.Max.X; x++ {
			if screen.GrayAt(x, y).Y < muted.Y {
				top, bottom = min(top, y), max(bottom, y)
			}
		}
	}
	if top > bottom || absSetting(top+bottom+1-2*deviceHeaderCenterY) > 2 {
		t.Fatalf("a engrenagem entre %d e %d não está alinhada ao centro %d", top, bottom, deviceHeaderCenterY)
	}
	if button.Min.Y+button.Max.Y != 2*deviceHeaderCenterY {
		t.Fatal("a área pressionável precisa compartilhar o centro do cabeçalho")
	}
}

func TestBibliotecaUsaMiniaturaGravadaNoPrimeiroQuadro(t *testing.T) {
	library := &shelf{data: t.TempDir(), books: []shelfBook{{path: "/mnt/us/livros/A.epub", coverPath: "capa.jpg", coverTag: "capa-v2"}}}
	item := shelfCoverJob{book: library.books[0], cacheDir: library.coverCacheDir()}
	if err := os.MkdirAll(item.cacheDir, 0700); err != nil {
		t.Fatal(err)
	}
	size := image.Pt(shelfSlotCoverWidth, shelfSlotCoverHeight)
	file, _ := item.cachePaths(size)
	art := image.NewGray(image.Rect(0, 0, 120, 160))
	art.SetGray(70, 70, color.Gray{Y: 90})
	if err := writeAtomic(item.cacheDir, file, func(out *os.File) error { return png.Encode(out, art) }); err != nil {
		t.Fatal(err)
	}
	// A different mounted path represents the same EPUB. It can be unavailable
	// while the cached thumbnail remains readable.
	library.books[0].path = "/Volumes/Kindle/livros/A.epub"
	library.loadVisibleCachedCovers()
	cover := library.books[0].slotCover
	if cover == nil || cover.GrayAt(70, 70).Y != 90 || len(library.pendingCovers()) != 0 {
		t.Fatal("uma miniatura persistida deve entrar na primeira composição sem abrir o EPUB")
	}
}

func TestBibliotecaAdiantamentoCedePrioridadeANavegacao(t *testing.T) {
	library := &shelf{books: make([]shelfBook, 13)}
	for i := range library.books {
		library.books[i] = shelfBook{path: fmt.Sprintf("%02d.epub", i), coverPath: "capa.jpg", coverPrepared: i < shelfPageSize, coverLoaded: i < shelfPageSize}
	}
	jobs := library.prefetchCovers()
	if len(jobs) != 1 || !jobs[0].prefetch || jobs[0].book.path != "06.epub" {
		t.Fatalf("prioridade na próxima tela: %+v", jobs)
	}
	var loader shelfCoverLoader
	loader.schedule(jobs)
	loader.pausePrefetch()
	if loader.delay != nil {
		t.Fatal("a entrada deve interromper o adiantamento")
	}
	library.page++
	visible := library.pendingCovers()
	if len(visible) != 3 || visible[0].prefetch || visible[0].book.path != "06.epub" {
		t.Fatalf("fila da tela aberta: %+v", visible)
	}
}

func TestVoltarAoInicioConfirmaToqueAntesDeAbrir(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	s := &shelf{books: []shelfBook{{title: "Dom Casmurro", pages: 20, savedPage: 2}}}
	ready := paintShelf(style, translations["pt"], s, "", shelfReady, -1, false, false)
	pressed := paintShelf(style, translations["pt"], s, "", shelfHomePressed, -1, false, false)
	probe := shelfHome.Min.Add(image.Pt(20, 20))
	if ready.GrayAt(probe.X, probe.Y) == pressed.GrayAt(probe.X, probe.Y) {
		t.Fatal("o botão deve mostrar um estado pressionado distinto")
	}
	panel := &testDisplay{}
	r := reader{shelf: s, style: style, labels: translations["pt"], panel: panel}
	if err := r.touchShelf(context.Background(), probe); err != nil {
		t.Fatal(err)
	}
	if !s.continueView || len(panel.renders) != 2 || !panel.renders[1] {
		t.Fatalf("esperava confirmação e Início: estado %t, quadros %d", s.continueView, len(panel.renders))
	}
}

func TestModoEscuroPreservaCapaEReinicio(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"]}
	r.deviceOptions.Dark = true
	art := image.NewGray(image.Rect(0, 0, 180, 260))
	rect(art, art.Bounds(), color.Gray{Y: 58})
	r.shelf = &shelf{books: []shelfBook{{title: "Livro", pages: 4, savedPage: 1, positionKnown: true, slotCover: art, panelCover: art}}}
	for _, home := range []bool{false, true} {
		r.shelf.continueView = home
		frame := r.displayFrame(r.shelfCanvas(shelfReady))
		area := shelfSlotCover(shelfSlot(0))
		if home {
			area = shelfPanelCover
		}
		x, y := (area.Min.X+area.Max.X)/2, area.Max.Y-90
		if frame.GrayAt(x, y).Y != 58 || frame.GrayAt(x-91, y).Y < 220 || frame.GrayAt(0, 0).Y > 20 || art.GrayAt(90, 170).Y != 58 {
			t.Fatalf("capa, contorno ou fundo incorretos no modo escuro, início=%v", home)
		}
	}
	r.settings = settingsRestarting
	frame := blank()
	if r.displayFrame(frame) != frame {
		t.Fatal("reinício invertido")
	}
}

func TestInterfaceMaiorPreservaLivroVisivelEPreferencia(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	s := &shelf{page: 1, books: make([]shelfBook, 12)}
	r := reader{style: style, labels: translations["pt"], data: data, shelf: s,
		saved: -1, settings: settingsReading, panel: &testDisplay{}}
	reading := readingOptions{Size: 74, Align: alignRight}
	if err := saveReaderPreferences(data, readerPreferences{Reading: reading}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := r.touchDeviceControls(ctx, deviceControlArea(7).Min); err != nil {
		t.Fatal(err)
	}
	if prefs := loadReaderPreferences(data); !prefs.Device.LargeInterface || prefs.Reading != reading {
		t.Fatal("a preferência da interface deve persistir sem alterar a tipografia do livro")
	}
	for i := range s.visibleBooks() {
		area := s.bookArea(i)
		if !s.coverArea(i).Inset(-3).In(area) || area.Overlaps(pageBack) || area.Overlaps(pageNext) {
			t.Fatalf("a linha %d não reserva áreas separadas para capa e navegação: %v", i, area)
		}
	}
	if got := s.visibleBooks(); !slices.Equal(got, []int{6, 7, 8}) {
		t.Fatalf("a Biblioteca deve continuar no mesmo trecho com três livros por tela: %v", got)
	}
	if err := r.touchDeviceControls(ctx, deviceControlArea(7).Min); err != nil {
		t.Fatal(err)
	}
	if got := s.visibleBooks(); !slices.Equal(got, []int{6, 7, 8, 9, 10, 11}) || s.page != 1 {
		t.Fatalf("restaurar a grade deve voltar à página 2: %v, página %d", got, s.page)
	}
	if loadReaderPreferences(data).Device.LargeInterface {
		t.Fatal("desligar a interface maior deve ficar salvo")
	}
}
