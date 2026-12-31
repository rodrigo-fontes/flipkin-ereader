package main

import (
	"bytes"
	"context"
	"image"
	"strings"
	"testing"
	"time"
)

func enableLandscapeForTest(t *testing.T) {
	t.Helper()
	prev := readerFeatureLandscape
	readerFeatureLandscape = true
	t.Cleanup(func() { readerFeatureLandscape = prev })
}

func landscapeReader(t *testing.T, enabled bool) *reader {
	t.Helper()
	enableLandscapeForTest(t)
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("Uma leitura em curso, com tempo para pensar e virar a página. ", 340)
	volume := &book{key: "livro", length: len(text), chapters: []chapter{{href: "cap.xhtml", paragraphs: []string{text}}}}
	panel := &testDisplay{inspect: func(frame *image.Gray) {
		if frame.Bounds() != image.Rect(0, 0, width, height) {
			t.Fatalf("quadro físico em %v", frame.Bounds())
		}
	}}
	r := &reader{data: t.TempDir(), style: style, labels: translations["pt"], panel: panel, reading: true, readingOptions: defaultReadingOptions}
	r.readingOptions.Landscape = enabled
	r.loadBook("livro.epub", volume)
	r.current = len(r.pages) / 2
	r.viewAnchor = r.pages[r.current].lines[2].at
	r.readingPending = true
	if err := r.saveReading(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, release := range r.closeSamples {
			release()
		}
		if r.closeBookFace != nil {
			r.closeBookFace()
		}
	})
	return r
}

func TestPaisagemTrocaPelaAbaPaginaPreservaAncora(t *testing.T) {
	ctx := context.Background()
	r := landscapeReader(t, false)
	at, portraitPage, portraitLines := r.activeAnchor(), r.current, len(r.pages[r.current].lines)
	r.panel = &quickTestDisplay{}
	for _, step := range []struct{ landscape, apply bool }{{true, false}, {true, true}, {false, true}} {
		if err := r.startTypography(ctx); err != nil {
			t.Fatal(err)
		}
		col := 0
		if step.landscape {
			col = 1
		}
		for _, area := range []image.Rectangle{textTabArea(int(textPage)), textCompositionArea(3, col, 2)} {
			if _, err := r.touch(ctx, area.Min.Add(image.Pt(30, 30))); err != nil {
				t.Fatal(err)
			}
		}
		if r.typographyOptions().Landscape != step.landscape || r.onLandscapePage() || r.screenCanvas().Bounds().Dx() != width {
			t.Fatal("o painel de texto deve continuar em retrato e guardar a escolha até Concluir")
		}
		if err := r.finishTypography(ctx, step.apply); err != nil {
			t.Fatal(err)
		}
		if step.apply {
			if r.typographyWork == nil {
				t.Fatal("repaginação em segundo plano ausente")
			}
			if err := r.finishTypographyWork(ctx, <-r.typographyWork, true); err != nil {
				t.Fatal(err)
			}
		}
		landscape := step.landscape && step.apply
		if r.onLandscapePage() != landscape || loadReaderPreferences(r.data).Reading.Landscape != landscape {
			t.Fatal("preferência incorreta após concluir ou cancelar")
		}
		saved, err := loadAnchor(r.position)
		if err != nil || saved != at || r.activeAnchor() != at || r.current != findPage(r.pages, r.book.chapters, at) || r.saved != r.current {
			t.Fatalf("âncora alterada %v %v %v", at, saved, err)
		}
		if !landscape {
			if r.current != portraitPage || len(r.pages[r.current].lines) != portraitLines {
				t.Fatal("paginação de retrato alterada")
			}
			continue
		}
		g := r.screenGeometry()
		if r.screenCanvas().Bounds() != image.Rect(0, 0, 1680, 1264) || len(r.pages[r.current].lines) >= portraitLines {
			t.Fatal("a página deve ser recomposta na largura maior e com menos linhas")
		}
		counted := buildPageMap(r.book, r.style, r.layoutFace(), r.readingOptions, false)
		if len(counted) != len(r.pages) {
			t.Fatal("a Biblioteca contou outra paginação")
		}
		for i, p := range r.pages {
			if counted[i].start != p.start {
				t.Fatalf("início diferente na página %d", i)
			}
			for _, row := range p.lines {
				if row.y >= g.footerTop() {
					t.Fatalf("texto no rodapé da página %d", i)
				}
			}
		}
	}
}

func TestPaisagemRecortesToqueEContraste(t *testing.T) {
	r := landscapeReader(t, true)
	g := r.screenGeometry()
	canvas := image.NewGray(g.bounds())
	for i := range canvas.Pix {
		canvas.Pix[i] = byte(i % 251)
	}
	for _, dark := range []bool{false, true} {
		r.deviceOptions.Dark = dark
		full := r.displayFrame(canvas)
		if full.Bounds() != image.Rect(0, 0, width, height) {
			t.Fatal(full.Bounds())
		}
		for _, area := range []image.Rectangle{g.topRight(foldArea), g.home(), g.status(), g.jump(), g.strip(), image.Rect(13, 150, 1529, 787)} {
			crop := r.displayFrame(canvas.SubImage(area).(*image.Gray))
			expected := image.Rect(area.Min.Y, height-area.Max.X, area.Max.Y, height-area.Min.X)
			if crop.Bounds() != expected {
				t.Fatalf("recorte %v: %v", area, crop.Bounds())
			}
			for y := expected.Min.Y; y < expected.Max.Y; y++ {
				for x := expected.Min.X; x < expected.Max.X; x++ {
					logical := r.screenTouch(image.Pt(x, y))
					want := canvas.GrayAt(logical.X, logical.Y).Y
					if dark {
						want = 255 - want
					}
					if !logical.In(area) || full.GrayAt(x, y).Y != want || crop.GrayAt(x, y).Y != want {
						t.Fatalf("pixel ou toque incorreto em %d,%d", x, y)
					}
				}
			}
		}
	}
	panel := &quickTestDisplay{}
	r.panel = panel
	if err := r.toggleFold(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(panel.regions) != 1 || panel.regions[0] != image.Rect(0, 0, foldSize+foldShadow, foldSize+foldShadow) {
		t.Fatalf("região enviada ao painel: %v", panel.regions)
	}
}

func TestPaisagemToquesMenusSelecaoETransicoes(t *testing.T) {
	ctx := context.Background()
	r := landscapeReader(t, true)
	g := r.screenGeometry()
	before := r.current
	tap := func(p image.Point) {
		t.Helper()
		if _, err := r.touch(ctx, r.screenTouch(p)); err != nil {
			t.Fatal(err)
		}
	}
	tap(image.Pt(450, height-1-1650))
	if r.current != before+1 {
		t.Fatal("não avançou à direita")
	}
	tap(image.Pt(450, height-1-530))
	if r.current != before {
		t.Fatal("não voltou no terço esquerdo")
	}
	tap(image.Pt(42, height-1-1440))
	tap(image.Pt(42, height/2))
	if r.settings != settingsQuick || r.onLandscapePage() || r.screenCanvas().Bounds().Dx() != width {
		t.Fatal("controles rápidos fora do retrato")
	}
	tap(quickClose.Min)
	if !r.onLandscapePage() {
		t.Fatal("não voltou à paisagem")
	}
	tap(image.Pt(width-42, 100))
	if r.settings != settingsJump || r.onLandscapePage() {
		t.Fatal("atalho do rodapé não abriu em retrato")
	}
	tap(jumpCancel.Min)
	if !r.onLandscapePage() {
		t.Fatal("não voltou à leitura")
	}
	row := r.pages[r.current].lines[2]
	point := image.Pt(1430, row.y-5)
	if ok, err := releaseReading(ctx, r, point, point, time.Second); err != nil || !ok || r.settings != settingsHighlight {
		t.Fatalf("seleção na borda direita: %v %v", ok, err)
	}
	if _, err := r.touch(ctx, g.bottomCenter(highlightSave).Min); err != nil || len(r.highlights) != 1 {
		t.Fatalf("salvar grifo em paisagem: %v", err)
	}
	r.deviceOptions.RestMode = restDiscrete
	sleep, usb := r.sleepCanvas(), r.usbCanvas()
	r.readingOptions.Landscape = false
	if !bytes.Equal(sleep.Pix, r.sleepCanvas().Pix) || !bytes.Equal(usb.Pix, r.usbCanvas().Pix) {
		t.Fatal("paisagem alterou o descanso ou USB")
	}
	r.readingOptions.Landscape = true
	tap(image.Pt(width-50, height-1-105))
	if r.reading || r.onLandscapePage() || r.screenTouch(image.Pt(120, 80)) != image.Pt(120, 80) {
		t.Fatal("o Início precisa recuperar o toque de retrato")
	}
}

func TestPaisagemOrientacaoDoOasisEBotoes(t *testing.T) {
	enableLandscapeForTest(t)
	r := reader{reading: true, readingOptions: readingOptions{Size: 44, Landscape: true}}
	for _, c := range []struct {
		orientation   string
		raw           image.Point
		advance, back uint16
	}{
		{"U", image.Pt(910, 99), 104, 109},
		{"D", image.Pt(353, 1580), 109, 104},
	} {
		if pageDirection(c.advance, c.orientation) != 1 || pageDirection(c.back, c.orientation) != -1 {
			t.Fatalf("botões na orientação %s", c.orientation)
		}
		for _, swap := range []bool{false, true} {
			limits := touchInfo{x: axis{0, 1263}, y: axis{0, 1679}}
			p := c.raw
			if swap {
				limits.x, limits.y = limits.y, limits.x
				p.X, p.Y = p.Y, p.X
			}
			if got := r.screenTouch(logicalTouch(p, limits, c.orientation)); got != image.Pt(1580, 910) {
				t.Fatalf("orientação %s, eixos trocados %t: %v", c.orientation, swap, got)
			}
		}
	}
}

func TestPaisagemEntraDesligadoPorPadrao(t *testing.T) {
	if readerFeatureLandscape {
		t.Fatal("readerFeatureLandscape deve entrar desligado por padrão até validação no Oasis")
	}
	r := &reader{reading: true, readingOptions: readingOptions{Size: 44, Landscape: true}, settings: settingsClosed}
	if r.onLandscapePage() {
		t.Fatal("com a flag desligada, onLandscapePage não pode ativar paisagem")
	}
	if got := r.readingOptions.geometry(); got != (pageGeometry{width, height}) {
		t.Fatalf("com a flag desligada, geometria deve ficar em retrato; veio %+v", got)
	}
	r.settings = settingsTypography
	r.textTab = textPage
	r.readingOptions.Landscape = false
	area := textCompositionArea(3, 1, 2)
	if err := r.touchTypography(context.Background(), image.Pt((area.Min.X+area.Max.X)/2, (area.Min.Y+area.Max.Y)/2)); err != nil {
		t.Fatal(err)
	}
	if r.typographyOptions().Landscape {
		t.Fatal("toque na área de paisagem não pode ativar o recurso com a flag desligada")
	}
}

func TestPaisagemDesligadaPreservaAbaPaginaEPrevia(t *testing.T) {
	if readerFeatureLandscape {
		t.Fatal("readerFeatureLandscape deve estar desligado neste teste")
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("Uma leitura em curso, com tempo para pensar e virar a página. ", 340)
	volume := &book{key: "livro", length: len(text), chapters: []chapter{{href: "cap.xhtml", paragraphs: []string{text}}}}
	r := &reader{data: t.TempDir(), style: style, labels: translations["pt"], panel: &testDisplay{}, reading: true, readingOptions: defaultReadingOptions}
	r.readingOptions.Landscape = true
	r.loadBook("livro.epub", volume)
	r.current = len(r.pages) / 2
	r.viewAnchor = r.pages[r.current].lines[2].at
	t.Cleanup(func() {
		for _, release := range r.closeSamples {
			release()
		}
		if r.closeBookFace != nil {
			r.closeBookFace()
		}
	})
	if err := r.startTypography(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.textTab = textPage

	// Com a flag desligada, os alvos da aba Página mantêm textOptionArea (y=1010/1163/1316, altura 110).
	if err := r.touchTypography(context.Background(), image.Pt(1180, 1371)); err != nil {
		t.Fatal(err)
	}
	if got := r.typographyOptions().Margins; got != 2 {
		t.Fatalf("toque em (1180,1371) com flag desligada deve selecionar Margens=Ampla (2); veio %d", got)
	}
	if err := r.touchTypography(context.Background(), image.Pt(1180, 1253)); err != nil {
		t.Fatal(err)
	}
	if got := r.typographyOptions().Spacing; got != 2 {
		t.Fatalf("toque em (1180,1253) com flag desligada deve selecionar Espaçamento=Amplo (2); veio %d", got)
	}

	// Na aba Composição, o toque continua alinhado a textCompositionArea (y=1010/1128/1246, altura 104).
	r.textTab = textComposition
	if err := r.touchTypography(context.Background(), image.Pt(1060, 1148)); err != nil {
		t.Fatal(err)
	}
	if got := r.typographyOptions().ParagraphGap; got != 2 {
		t.Fatalf("toque em (1060,1148) na aba Composição deve selecionar ParagraphGap=Amplo (2); veio %d", got)
	}
	if err := r.touchTypography(context.Background(), image.Pt(1060, 1280)); err != nil {
		t.Fatal(err)
	}
	if got := r.typographyOptions().ParagraphIndent; got != 2 {
		t.Fatalf("toque em (1060,1280) na aba Composição deve selecionar ParagraphIndent=Longo (2); veio %d", got)
	}

	// Mesmo com paisagem:true gravado nas preferências, quickCanvas e typographyPreview mantêm o comportamento em retrato.
	r.typographyDraft = nil
	r.settings = settingsQuick
	quick := r.quickCanvas(image.Rectangle{})
	panel, _, _, _ := r.quickActions()
	if got := darkPixels(quick, image.Rect(margin, panel.Max.Y+60, right, height-margin)); got == 0 {
		t.Fatal("quickCanvas não pode apagar a página de fundo com paisagem:true quando a flag está desligada")
	}
	r.settings = settingsTypography
	prev := r.typographyPreview()
	if got := darkPixels(prev, image.Rect(margin, bodyArea.Min.Y, right, textPanel.Min.Y-40)); got == 0 {
		t.Fatal("typographyPreview deve desenhar o texto em retrato quando a flag está desligada")
	}
}
