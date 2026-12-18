package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestEPUBInfoExplicaOrigemDaPaginacao(t *testing.T) {
	tests := []struct {
		name, metadata, property, spineTOC, navigation string
		markers                                        int
		sourceISBN                                     string
	}{
		{
			name:     "EPUB 3 com duplicata, link externo e item da navegação comum",
			metadata: `<meta property="pageBreakSource">urn:isbn:9780375704024</meta>`,
			property: `properties="nav" href="nav.xhtml" media-type="application/xhtml+xml"`,
			navigation: `<html xmlns:epub="http://www.idpf.org/2007/ops"><body>
				<nav epub:type="toc"><a href="texto.xhtml#sumario">Capítulo</a></nav>
				<nav epub:type="page-list"><ol>
				<li><a href="texto.xhtml#i">i</a></li>
				<li><a href="./texto.xhtml#i">i</a></li>
				<li><a href="texto.xhtml#22">22</a></li>
				<li><a href="https://example.com/texto.xhtml#99">99</a></li>
				<li><a href="inexistente.xhtml#8">8</a></li>
				</ol></nav></body></html>`,
			markers: 2, sourceISBN: "9780375704024",
		},
		{
			name:       "EPUB 2 com lista NCX",
			metadata:   `<meta name="pageBreakSource" content="9780375704024"/>`,
			property:   `href="nav.xhtml" media-type="application/x-dtbncx+xml"`,
			spineTOC:   `toc="navegacao"`,
			navigation: `<ncx><pageList><pageTarget><content src="texto.xhtml#15"/></pageTarget></pageList></ncx>`,
			markers:    1, sourceISBN: "9780375704024",
		},
		{
			name:       "origem antiga com referência explícita",
			metadata:   `<source id="impresso">0-375-70402-7</source><meta refines="#impresso" property="source-of">pagination</meta>`,
			sourceISBN: "9780375704024",
		},
		{
			name:       "EPUB sem fonte editorial declarada",
			metadata:   `<source id="impresso">9780375704024</source><meta property="pageBreakSource">none</meta>`,
			property:   `properties="nav" href="nav.xhtml" media-type="application/xhtml+xml"`,
			navigation: `<html xmlns:epub="http://www.idpf.org/2007/ops"><nav epub:type="page-list"><a href="../outside.xhtml">7</a>`,
		},
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "livro.epub")
			file, err := os.Create(filename)
			if err != nil {
				t.Fatal(err)
			}
			writer := zip.NewWriter(file)
			entries := map[string]string{
				"META-INF/container.xml": `<container><rootfiles><rootfile full-path="OPS/livro.opf"/></rootfiles></container>`,
				"OPS/livro.opf": fmt.Sprintf(`<package unique-identifier="livro">
					<metadata><title>Livro</title><identifier id="livro">urn:isbn:9780306406157</identifier><publisher>Editora Exemplo</publisher><date>2025</date>%s</metadata>
					<manifest><item id="texto" href="texto.xhtml" media-type="application/xhtml+xml"/><item id="navegacao" %s/></manifest>
					<spine %s><itemref idref="texto"/></spine>
					</package>`, test.metadata, test.property, test.spineTOC),
				"OPS/texto.xhtml": `<html><body><p>Texto legível do livro.</p></body></html>`,
				"OPS/nav.xhtml":   test.navigation,
			}
			for name, text := range entries {
				entry, err := writer.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := entry.Write([]byte(text)); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			r := reader{style: style, data: t.TempDir()}
			var output bytes.Buffer
			if err := r.writeEPUBInfo(&output, filename, epubInfoOptions{}); err != nil {
				t.Fatal(err)
			}
			var info struct {
				ISBN       string                 `json:"isbn"`
				Pagination epubPaginationEvidence `json:"paginacao_epub"`
			}
			if err := json.Unmarshal(output.Bytes(), &info); err != nil {
				t.Fatal(err)
			}
			want := epubPaginationEvidence{Publisher: "Editora Exemplo", PublicationDate: "2025", SourceISBN: test.sourceISBN, PageMarkers: test.markers, Estimate: 1}
			if info.ISBN != "9780306406157" || info.Pagination != want {
				t.Fatalf("a identificação e os indícios de paginação devem ser independentes: %+v; esperado %+v", info, want)
			}
		})
	}
}
