package main

import (
	"context"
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
