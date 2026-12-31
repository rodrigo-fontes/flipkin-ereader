package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func simpleReaderPDF() []byte {
	draw := "0 g\n10 10 80 130 re\nf\n"
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 150] /Resources << >> /Contents 5 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 120 150] /Resources << >> /Contents 5 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(draw), draw),
	}
	return assembleReaderPDF(objects)
}

func assembleReaderPDF(objects []string) []byte {
	var doc strings.Builder
	doc.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, value := range objects {
		offsets[i] = doc.Len()
		fmt.Fprintf(&doc, "%d 0 obj\n%s\nendobj\n", i+1, value)
	}
	xref := doc.Len()
	fmt.Fprintf(&doc, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&doc, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&doc, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(doc.String())
}

func TestPDFAbrePelaBibliotecaEGravaPaginaLocal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Documento.PDF")
	if err := os.WriteFile(path, simpleReaderPDF(), 0600); err != nil {
		t.Fatal(err)
	}
	library := &shelf{dir: dir, data: dir}
	if err := library.refresh(); err != nil {
		t.Fatal(err)
	}
	if len(library.books) != 1 || library.books[0].title != "Documento" {
		t.Fatalf("biblioteca não listou o PDF: %+v", library.books)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{shelf: library, data: dir, style: style, labels: translations["pt"], panel: &testDisplay{}}
	ctx := context.Background()
	if err := r.openShelfBook(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsPDF || r.pdf.frame == nil || r.pdf.current != 0 || r.pdf.count != 2 {
		t.Fatalf("PDF inicial: página %d/%d, erro=%t", r.pdf.current, r.pdf.count, r.pdf.readFailed)
	}
	view := r.pdf.frame
	if view.GrayAt(view.Bounds().Dx()/2, view.Bounds().Dy()/2).Y != 0 {
		t.Fatal("o retângulo preto do PDF não foi desenhado")
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if r.pdf.current != 1 || loadPDFPosition(dir, r.pdf.key) != 1 {
		t.Fatalf("a página deve mudar e ser salva: %d", r.pdf.current)
	}
	if err := r.touchPDF(ctx, footerArea.Min); err != nil {
		t.Fatal(err)
	}
	if err := r.openShelfBook(ctx, 0); err != nil || r.pdf.current != 1 {
		t.Fatalf("reabertura deve voltar à página salva: %d, %v", r.pdf.current, err)
	}
	if r.book != nil || r.reading {
		t.Fatal("posição do PDF deve ficar separada do fluxo EPUB")
	}
}

func TestPDFZoomUsaImagemDentroDoQuadro(t *testing.T) {
	for _, bounds := range []image.Rectangle{image.Rect(0, 0, 18, 92), image.Rect(0, 0, 92, 18)} {
		page := image.NewGray(bounds)
		canvas := blank()
		for pan := 0; pan <= 2; pan++ {
			drawPDFPage(canvas, page, true, pan)
			if canvas.GrayAt(pdfBody.Min.X, pdfBody.Min.Y).Y != 0 ||
				canvas.GrayAt(pdfBody.Min.X-1, pdfBody.Min.Y) != white {
				t.Fatal("o zoom deve preservar a moldura e desenhar toda a área visível")
			}
		}
	}
}

func TestPDFZoomCobreTudoNosDoisEixos(t *testing.T) {
	for _, size := range []image.Point{{X: 300, Y: 1500}, {X: 1750, Y: 180}, {X: 1136, Y: 1276}, {X: 1, Y: 2048}} {
		bounds := image.Rectangle{Max: size}
		first, steps, horizontal := pdfViewport(bounds, 0)
		if first.Min != bounds.Min || steps < 1 {
			t.Fatalf("início do zoom inválido: %v", first)
		}
		previous := first
		for i := 1; i < steps; i++ {
			crop, _, _ := pdfViewport(bounds, i)
			if !crop.In(bounds) || crop.Size() != first.Size() || horizontal && crop.Min.X > previous.Max.X || !horizontal && crop.Min.Y > previous.Max.Y {
				t.Fatalf("lacuna no zoom entre %v e %v", previous, crop)
			}
			previous = crop
		}
		if previous.Max != bounds.Max {
			t.Fatalf("fim ausente: %v em %v", previous, bounds)
		}
	}
}

func TestPDFCancelamentoELimites(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result := readLocalPDF(ctx, filepath.Join(dir, "inexistente.pdf"), dir); !errors.Is(result.err, context.Canceled) {
		t.Fatal(result.err)
	}
	if err := preparePDFFonts(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(pdfFontsPath(dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancelamento gravou fontes")
	}
	ctx = context.Background()
	for _, tc := range []struct {
		header   string
		tooLarge bool
	}{
		{"<< /Height 7016 /Subtype /Image /Width 4960 >>", true},
		{"<< /Width 2480 /Height 3508 /Subtype/Image >>", false},
		{"<< /Width 2147483647 /Subtype/Image /Height 300 >>", true},
		{"<< /Width 3000 0 R /Height 5000 /Subtype/Image >>", false},
		{"<< /Width 3000 /Height 5000 >> << /Subtype/Image >>", false},
	} {
		if got := errors.Is(checkPDFImages(ctx, []byte(tc.header)), errPDFTooLarge); got != tc.tooLarge {
			t.Errorf("limite incorreto para %s", tc.header)
		}
	}
	path := filepath.Join(dir, "longo.pdf")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, maxPDFBytes+1); err != nil {
		t.Fatal(err)
	}
	if result := readLocalPDF(ctx, path, dir); !errors.Is(result.err, errPDFTooLarge) || len(result.file) > 0 {
		t.Fatal("arquivo grande lido")
	}
}

func TestPDFRecortesRepousoEVolta(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	s := &shelf{books: []shelfBook{{path: "a.epub", savedPage: 1, pages: 2, key: "a"}, {path: "b.pdf", savedPage: -1}}, selected: 0}
	r := reader{labels: translations["pt"], style: style, settings: settingsPDF, panel: &testDisplay{}, book: &book{key: "a", title: "anterior"}, bookPath: "a.epub", shelf: s, pages: make([]page, 2)}
	r.pdf = pdfReading{title: strings.Repeat("Título grande ", 10), frame: image.NewGray(image.Rect(0, 0, 300, 1500)), count: 2}
	r.deviceOptions.RestMode = restCover
	if _, ok := r.sleepBookPosition(); ok {
		t.Fatal("o repouso usaria a posição do EPUB anterior")
	}
	r.paintSleepCanvas(func() *image.Gray { t.Fatal("o repouso usaria a capa do EPUB anterior"); return nil })
	mark := blank()
	paintMark(mark, style)
	canvas := r.screenCanvas()
	for y := 0; y < deviceHeaderRuleY; y++ {
		start, end := canvas.PixOffset(0, y), canvas.PixOffset(pdfHeader.Min.X, y)
		if !bytes.Equal(mark.Pix[start:end], canvas.Pix[start:end]) {
			t.Fatal("o título atingiu a marca")
		}
	}
	tap := func(point image.Point) {
		t.Helper()
		if _, err := r.touch(context.Background(), point); err != nil {
			t.Fatal(err)
		}
	}
	tap(pdfZoom.Min)
	tap(pdfBody.Max.Sub(image.Pt(1, 1)))
	if !r.pdf.zoom || r.pdf.pan != 1 {
		t.Fatal("não avançou um recorte")
	}
	tap(pdfBody.Min)
	if r.pdf.pan != 0 {
		t.Fatal("não voltou ao primeiro recorte")
	}
	tap(footerArea.Min)
	if _, ok := r.sleepBookPosition(); !ok || r.settings != settingsClosed || r.pdf.frame != nil {
		t.Fatal("não voltou à Biblioteca com a posição anterior")
	}
}

func TestPDFFontesClassicasSemSistema(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	if err := preparePDFFonts(ctx, dir); err != nil {
		t.Fatal(err)
	}
	// Glyphs at fixed positions. Missing-glyph boxes for both letters look
	// identical. Real outlines must be distinct and paint dark pixels.
	draw := "BT /F1 24 Tf 10 60 Td (I) Tj 64 0 Td (W) Tj ET\n"
	for _, family := range []string{"Times-Roman", "Times-Italic", "Courier", "Helvetica"} {
		doc := assembleReaderPDF([]string{
			"<< /Type /Catalog /Pages 2 0 R >>",
			"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 128 128] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
			"<< /Type /Font /Subtype /Type1 /BaseFont /" + family + " /Encoding /WinAnsiEncoding >>",
			fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(draw), draw),
		})
		result := renderPDFPage(ctx, doc, "", 0, pdfFontsPath(dir))
		if result.err != nil {
			t.Fatal(result.err)
		}
		half := result.frame.Bounds().Dx() / 2
		left, right := 0, 0
		for i, value := range result.frame.Pix {
			if value < 128 {
				if i%result.frame.Stride < half {
					left++
				} else {
					right++
				}
			}
		}
		if left == 0 || right <= left {
			t.Fatalf("%s sem glifos legíveis: I=%d W=%d", family, left, right)
		}
	}
}

type testRegionDisplay struct{ testDisplay }

func (d *testRegionDisplay) showRegion(ctx context.Context, img *image.Gray, _ image.Rectangle) error {
	return d.show(ctx, img, false)
}

func TestPDFNomeFonteLatin1NaoDerrubaLeitor(t *testing.T) {
	ctx := context.Background()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	draw := "BT /F1 24 Tf 10 60 Td (A) Tj ET\n"
	montaPDF := func(family string) []byte {
		return assembleReaderPDF([]string{
			"<< /Type /Catalog /Pages 2 0 R >>",
			"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 128 128] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>",
			"<< /Type /Font /Subtype /Type1 /BaseFont /" + family + " /Encoding /WinAnsiEncoding >>",
			fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(draw), draw),
		})
	}

	for _, tc := range []struct {
		family     string
		wantFailed bool
	}{
		{"Jo#e3o-Bold", true},
		{"Constru#e7#e3o,Bold", true},
		{"Joao-Bold", false},
	} {
		t.Run(tc.family, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "fonte.pdf")
			if err := os.WriteFile(path, montaPDF(tc.family), 0600); err != nil {
				t.Fatal(err)
			}
			library := &shelf{dir: dir, data: dir}
			if err := library.refresh(); err != nil {
				t.Fatal(err)
			}
			r := reader{shelf: library, data: dir, style: style, labels: translations["pt"], panel: &testRegionDisplay{}}
			if err := r.openShelfBook(ctx, 0); err != nil {
				t.Fatal(err)
			}
			if r.pdf.work == nil {
				t.Fatal("esperava renderização em segundo plano com regionDisplay")
			}
			res := <-r.pdf.work
			if err := r.finishPDF(ctx, res, true); err != nil {
				t.Fatal(err)
			}
			if r.settings != settingsPDF {
				t.Fatalf("esperava tela PDF, veio %v", r.settings)
			}
			if r.pdf.readFailed != tc.wantFailed {
				t.Fatalf("%s: readFailed=%t, esperava %t (err=%v)", tc.family, r.pdf.readFailed, tc.wantFailed, res.err)
			}
			if tc.wantFailed && r.pdf.frame != nil {
				t.Fatalf("%s: frame deveria ser nil em erro", tc.family)
			}
			if !tc.wantFailed && r.pdf.frame == nil {
				t.Fatalf("%s: deveria abrir normalmente", tc.family)
			}
		})
	}
}
